import { Alert, Autocomplete, Checkbox, Group, NumberInput, SegmentedControl, Select, SimpleGrid, Stack, Text, TextInput, type ComboboxItem } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { useRegistry } from '../../api/hooks';
import { tk } from '../../i18n';
import { useRegistryText } from '../../lib/registryText';
import { api, unwrap, type Schemas } from '../../api/client';
import { Info, info } from '../../help/help';
import { useProblem, type FormTab } from '../../kit/KtFormState';
import { byName } from '../../kit/KtOrderedLinks';
import type { Problem } from '../../lib/problems';
import { appRule, rules, type Rule } from '../../lib/validate';
import type { FormProps } from '../define';
import { useOptions } from '../rest';
import { LinkRows, PickLink, RowList, useBind, type Row } from './ui';

const OS = ['android', 'ios', 'windows', 'macos'];
const osOptions = (t: (k: string) => string) => OS.map((o) => ({ value: o, label: t(`os.${o}`) }));
const rowsOf = (d: FormProps['d'], k: string) => (d[k] as Row[] | null) ?? [];

import { ListRefresh } from './listRefresh';
import { PlaceMap } from './place';

/** The operating system of a group; it can't change once the group is saved. */
export function OsField(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind({ ...p, ro: p.ro || !!p.id });
  return b.pick('os', t('f.os'), osOptions(t));
}

export function useSoftwareTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  return [{ id: 'apps', label: t('f.apps'), fields: ['packages'], content: () => <SoftwareList {...p} /> }];
}

export function useHardwareTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  return [{ id: 'features', label: t('f.features'), fields: ['features'], content: () => <HardwareFeatures {...p} /> }];
}

export function useWifiTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  return [{ id: 'networks', label: t('f.networks'), fields: ['networks'], content: () => <WifiNetworks {...p} /> }];
}

export function useScheduleTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  const holidays = useOptions('/holidays');
  return [
    { id: 'windows', label: t('f.windows'), fields: ['windows'], content: () => <Windows {...p} /> },
    {
      id: 'holidays', label: t('f.holidays'), fields: ['holidays'], content: () => (
        <Stack gap="xs">
          <Text size="xs" c="dimmed">{t('f.holidaysHint')}</Text>
          <LinkRows ro={p.ro} field="holidayId" kind="holiday" options={holidays} rows={rowsOf(p.d, 'holidays')} onChange={(r) => p.set('holidays', r.map((x) => ({ holidayId: x.holidayId })))} />
        </Stack>
      ),
    },
  ];
}

export function useDomainTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  return [
    { id: 'domains', label: t('f.domains'), fields: ['domains'], content: () => <DomainList {...p} /> },
    { id: 'source', label: t('f.selfUpdating'), fields: ['sourceUrl', 'sourceFormat', 'refreshHours'], content: () => <DomainSource {...p} /> },
  ];
}

export function usePhoneTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  return [{ id: 'numbers', label: t('f.numbers'), fields: ['numbers'], content: () => <PhoneNumbers {...p} /> }];
}

export function usePlaceTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  return [{ id: 'place', label: t('f.location'), fields: ['address', 'lat', 'lon', 'radiusM'], content: () => <PlaceFields {...p} /> }];
}

/** Marks rows of a list that are empty, there twice or not what they should be, before anything is sent. */
export const rowProblems = (list: string, field: string, rule: Rule = rules.any) => (d: FormProps['d']): Problem[] => {
  const seen = new Set<string>();
  return rowsOf(d, list).flatMap((r, i) => {
    const v = String(r[field] ?? '').trim().toLowerCase();
    const code = !v ? 'required' : seen.has(v) ? 'duplicate' : rule(String(r[field]));
    seen.add(v);
    return code ? [{ path: `${list}[${i}].${field}`, code }] : [];
  });
};

export const appProblems = (d: FormProps['d']) => rowProblems('packages', 'packageName', appRule(String(d.os ?? 'android')))(d);

export const wifiProblems = (d: FormProps['d']): Problem[] => [
  ...rowProblems('networks', 'ssid', rules.ssid)(d),
  // WPA3 on its own takes a password of any length.
  ...rowsOf(d, 'networks').flatMap((r, i) => {
    if (r.action !== 'add' || r.security === 'open' || r.security === 'wpa3') return [];
    const code = rules.wpaPassword(String(r.password ?? ''));
    return code ? [{ path: `networks[${i}].password`, code }] : [];
  }),
];

export const sourceProblems = (d: FormProps['d']): Problem[] => {
  const code = rules.https(String(d.sourceUrl ?? ''));
  return [...rowProblems('domains', 'domain', rules.domain)(d), ...(code ? [{ path: 'sourceUrl', code }] : [])];
};

export const windowProblems = (d: FormProps['d']): Problem[] => rowsOf(d, 'windows').flatMap((w, i) => {
  const at = `windows[${i}].`;
  const out: Problem[] = [];
  if (!w.daysMask) out.push({ path: `${at}daysMask`, code: 'days' });
  for (const k of ['start', 'end']) {
    const code = w[k] ? rules.time(String(w[k])) : 'required';
    if (code) out.push({ path: at + k, code });
  }
  const earns = w.mode !== 'no_access' && !!w.earningAllowed;
  if (earns && !w.earningId) out.push({ path: `${at}earningId`, code: 'choose_earning' });
  if (w.mode === 'time_limited' && !Number(w.limitMinutes) && !earns && !w.allowBank) out.push({ path: `${at}limitMinutes`, code: 'window_limit' });
  return out;
});

export const holidayProblems = (d: FormProps['d']): Problem[] => {
  const out: Problem[] = [];
  if (!d.startDate || rules.date(String(d.startDate))) out.push({ path: 'startDate', code: 'date' });
  if (!d.endDate || rules.date(String(d.endDate))) out.push({ path: 'endDate', code: 'date' });
  else if (String(d.endDate) < String(d.startDate)) out.push({ path: 'endDate', code: 'end_before_start' });
  return out;
};

export const placeProblems = (d: FormProps['d']): Problem[] => (d.lat == null || d.lon == null ? [{ path: 'lat', code: 'place' }] : []);

type Known = Schemas['DevicesCatalogApp'];
/** A Windows program that is known by its folder stands for everything in it. */
const wholeFolder = (id: string) => /[\\/]\*$/.test(id);

/** Programs seen on the devices, found by name or by id; anything else can be typed in. */
function SoftwareList(p: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  const os = String(p.d.os ?? 'android');
  const known = useQuery({ queryKey: ['apps', os], queryFn: () => unwrap(api.GET('/api/v1/apps', { params: { query: { os: os as 'android' } } })) }).data ?? [];
  const byId = new Map(known.map((a) => [a.package.toLowerCase(), a]));
  const nameOf = (a: Known) => (a.label || a.package) + (wholeFolder(a.package) ? ' *' : '');
  const taken = new Set(rowsOf(p.d, 'packages').map((r) => String(r.packageName ?? '').toLowerCase()));
  const pc = os === 'windows', apple = os === 'ios';
  return (
    <Stack gap="xs">
      <Text size="xs" c="dimmed">{apple ? t('f.packagesHintIos') : t(known.length ? 'f.knownApps' : 'f.knownAppsNone')}{pc && ` ${t('f.packagesHintPc')}`}</Text>
      {known.some((a) => wholeFolder(a.package)) && <Text size="xs" c="dimmed">{t('f.folderHint')}</Text>}
      <RowList ro={p.ro} rows={rowsOf(p.d, 'packages')} onChange={(r) => p.set('packages', r)} blank={() => ({ packageName: '' })} addLabel={t('f.addApp')}
        render={(r, set, i) => {
          const value = String(r.packageName ?? '');
          const app = byId.get(value.toLowerCase());
          return (
            <Autocomplete
              {...(app ? { label: nameOf(app) } : os === 'android' ? info('packageName', t('f.packageName')) : { label: t(apple ? 'f.bundleId' : 'f.programName') })} placeholder={t('f.searchApps')} value={value} limit={60} disabled={p.ro} style={{ flex: 1 }} maxDropdownHeight={320}
              data={known.filter((a) => a.package.toLowerCase() === value.toLowerCase() || !taken.has(a.package.toLowerCase())).map((a) => a.package)}
              filter={({ options, search, limit }) => {
                const q = search.trim().toLowerCase();
                const hit = (id: string) => id.toLowerCase().includes(q) || !!byId.get(id.toLowerCase())?.label.toLowerCase().includes(q);
                // With a finished choice in the field, opening the list shows everything again.
                return (options as ComboboxItem[]).filter((o) => !q || byId.has(q) || hit(o.value)).slice(0, limit);
              }}
              renderOption={({ option }) => {
                const a = byId.get(option.value.toLowerCase());
                return <div><Text size="sm">{a ? nameOf(a) : option.value}</Text><Text size="xs" c="dimmed" style={{ wordBreak: 'break-all' }}>{option.value}</Text></div>;
              }}
              error={problem(`packages[${i}].packageName`)} onChange={(v) => set('packageName', v)} />
          );
        }} />
    </Stack>
  );
}

function HardwareFeatures(p: FormProps) {
  const { t } = useTranslation();
  const reg = useRegistryText();
  const registry = useRegistry().data;
  const os = String(p.d.os ?? 'android');
  const features = (registry?.hardware ?? []).filter((f) => f.os === os).sort((a, b) => byName(reg(a.name), reg(b.name)));
  const items = rowsOf(p.d, 'features');
  const action = (id: string) => (items.find((x) => x.featureId === id)?.action as string | undefined) ?? '';
  const setAction = (id: string, a: string) => p.set('features', [...items.filter((x) => x.featureId !== id), ...(a ? [{ featureId: id, action: a }] : [])]);
  return (
    <Stack>
      <Text size="xs" c="dimmed">{t('f.hardwareHint')}</Text>
        {features.map((f) => (
          <Group key={f.id} justify="space-between" wrap="nowrap">
            <Text size="sm">{reg(f.name)}</Text>
            <SegmentedControl size="xs" disabled={p.ro} value={action(f.id)} onChange={(v) => setAction(f.id, v)}
              data={[{ value: '', label: t('settings.unset') }, { value: 'allow', label: t('f.allow') }, { value: 'block', label: t('f.block') }]} />
          </Group>
        ))}
    </Stack>
  );
}

function WifiNetworks(p: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  return (
    <Stack gap="xs">
      <Text size="xs" c="dimmed">{t('f.wifiHint')}</Text>
      <RowList ordered ro={p.ro} rows={rowsOf(p.d, 'networks')} onChange={(r) => p.set('networks', r)} addLabel={t('f.addNetwork')}
        blank={() => ({ ssid: '', action: 'add', security: 'wpa2', hidden: false, autoJoin: true })}
        render={(r, set, i) => (
          <>
            <TextInput error={problem(`networks[${i}].ssid`)} {...info('ssid', t('f.ssid'))} value={String(r.ssid ?? '')} onChange={(e) => set('ssid', e.currentTarget.value)} disabled={p.ro} maxLength={32} />
            <Group gap={2} wrap="nowrap"><SegmentedControl size="xs" disabled={p.ro} value={String(r.action)} onChange={(v) => set('action', v)} data={[{ value: 'add', label: t('f.wifiAdd') }, { value: 'allow', label: t('f.allow') }, { value: 'block', label: t('f.block') }]} /><Info id="wifiAction" /></Group>
            {r.action === 'add' && (
              <>
                <Group gap={2} wrap="nowrap"><SegmentedControl size="xs" disabled={p.ro} value={String(r.security)} onChange={(v) => set('security', v)} data={['open', 'wpa2', 'wpa3', 'wpa2_wpa3']} /><Info id="wifiSecurity" /></Group>
                {r.security !== 'open' && (
                  <TextInput label={t('f.password')} error={problem(`networks[${i}].password`)} type="password" disabled={p.ro} value={r.password === undefined ? '' : String(r.password)} placeholder={r.hasPassword ? t('f.passwordKept') : ''} onChange={(e) => set('password', e.currentTarget.value)} />
                )}
                <Checkbox {...info('wifiHidden', t('f.hidden'))} checked={!!r.hidden} onChange={(e) => set('hidden', e.currentTarget.checked)} disabled={p.ro} />
                <Checkbox {...info('autoJoin', t('f.autoJoin'))} checked={!!r.autoJoin} onChange={(e) => set('autoJoin', e.currentTarget.checked)} disabled={p.ro} />
              </>
            )}
          </>
        )} />
    </Stack>
  );
}

const DAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];

function Windows(p: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  const earnings = useOptions('/earnings');
  const software = useOptions('/software-groups', undefined, undefined, (e) => t(`os.${String(e.os)}`));
  return (
    <Stack gap="xs">
        <Text size="xs" c="dimmed">{t('f.windowsHint')}</Text>
        <RowList ordered ro={p.ro} rows={rowsOf(p.d, 'windows')} onChange={(r) => p.set('windows', r)} addLabel={t('f.addWindow')}
          blank={() => ({ daysMask: 127, start: '08:00', end: '20:00', mode: 'time_limited', limitMinutes: 120, earningAllowed: false, allowBank: false, lockStatusBar: false })}
          render={(r, set, i) => {
            const at = (f: string) => problem(`windows[${i}].${f}`);
            const mask = Number(r.daysMask ?? 0);
            const mode = String(r.mode);
            return (
              <Stack gap="xs" style={{ flex: 1 }}>
                <Group gap="xs">
                  {DAYS.map((n, i) => (
                    <Checkbox key={n} size="xs" label={t(`day.${n}`)} disabled={p.ro} checked={!!(mask & (1 << i))} onChange={(e) => set('daysMask', e.currentTarget.checked ? mask | (1 << i) : mask & ~(1 << i))} />
                  ))}
                </Group>
                {at('daysMask') && <Text size="xs" c="red">{at('daysMask')}</Text>}
                <Group gap="xs" align="flex-start" className="kt-row">
                  <TextInput type="time" error={at('start')} {...info('windowTimes', t('f.start'))} value={String(r.start ?? '')} onChange={(e) => set('start', e.currentTarget.value)} disabled={p.ro} w={120} />
                  <TextInput type="time" error={at('end')} label={t('f.end')} value={r.end === '24:00' ? '00:00' : String(r.end ?? '')} onChange={(e) => set('end', e.currentTarget.value)} disabled={p.ro} w={120} />
                  <Group gap={2} wrap="nowrap"><SegmentedControl size="xs" disabled={p.ro} value={mode} onChange={(v) => set('mode', v)} data={[{ value: 'unlimited', label: t('f.unlimited') }, { value: 'time_limited', label: t('f.timeLimited') }, { value: 'no_access', label: t('f.noAccess') }]} /><Info id="windowMode" /></Group>
                  {mode === 'time_limited' && <NumberInput error={at('limitMinutes')} {...info('windowLimit', t('f.limitMinutes'))} min={0} max={1440} value={Number(r.limitMinutes ?? 0)} onChange={(v) => set('limitMinutes', Number(v) || 0)} disabled={p.ro} w={110} />}
                </Group>
                <Checkbox {...info('canEarn', t('f.canEarn'))} disabled={p.ro || mode === 'no_access'} checked={mode !== 'no_access' && !!r.earningAllowed} onChange={(e) => set('earningAllowed', e.currentTarget.checked)} />
                {mode !== 'no_access' && !!r.earningAllowed && (
                  <PickLink kind="earning" label={t('f.earning')} description={t('f.earningOverrideHint')} error={at('earningId')} options={earnings} value={r.earningId as string | undefined} onChange={(v) => set('earningId', v)} ro={p.ro} />
                )}
                {mode === 'time_limited' && <Checkbox {...info('allowBank', t('f.allowBank'))} disabled={p.ro} checked={!!r.allowBank} onChange={(e) => set('allowBank', e.currentTarget.checked)} />}
                {mode === 'time_limited' && !!r.earningAllowed && !r.allowBank && <Alert color="yellow" variant="light">{t('f.bankWarning')}</Alert>}
                {mode === 'no_access' && (
                  <>
                    <Checkbox {...info('lockStatusBar', t('f.lockStatusBar'))} disabled={p.ro} checked={!!r.lockStatusBar} onChange={(e) => set('lockStatusBar', e.currentTarget.checked)} />
                    <Text size="xs" c="dimmed">{t('f.allowedAppsNoAccess')}</Text>
                    <PickLink kind="software-group" aria-label={t('f.allowedApps')} placeholder={t('f.noneOption')} options={software} value={r.softwareGroupId as string | undefined} onChange={(v) => set('softwareGroupId', v)} clearable ro={p.ro} />
                  </>
                )}
              </Stack>
            );
          }} />
    </Stack>
  );
}

export const BEHAVIORS = [{ id: 'as_day', label: tk('f.asDay') }, { id: 'unlimited', label: tk('f.unlimited') }, { id: 'no_access', label: tk('f.noAccess') }];

export function HolidayForm(p: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  const asDay = p.d.behavior === 'as_day';
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <TextInput type="date" error={problem('startDate')} label={t('f.startDate')} value={String(p.d.startDate ?? '')} onChange={(e) => p.set('startDate', e.currentTarget.value)} disabled={p.ro} />
        <TextInput type="date" error={problem('endDate')} {...info('holidayEnd', t('f.endDate'))} value={String(p.d.endDate ?? '')} onChange={(e) => p.set('endDate', e.currentTarget.value)} disabled={p.ro} />
        <Select {...info('behavior', t('f.behavior'))} disabled={p.ro} allowDeselect={false} value={String(p.d.behavior)} data={BEHAVIORS.map((x) => ({ value: x.id, label: t(x.label) }))}
          onChange={(v) => { p.set('behavior', v); p.set('weekday', v === 'as_day' ? 1 : 0); }} />
        {asDay && <Select {...info('weekday', t('f.weekday'))} disabled={p.ro} allowDeselect={false} value={String(p.d.weekday)} data={DAYS.map((n, i) => ({ value: String(i + 1), label: t(`day.${n}`) }))} onChange={(v) => p.set('weekday', Number(v))} />}
      </SimpleGrid>
      <Text size="xs" c="dimmed">{t('f.holidayHint')}</Text>
    </Stack>
  );
}

function DomainSource(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  return (
    <Stack>
      {b.text('sourceUrl', t('f.sourceUrl'), { placeholder: 'https://' })}
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {b.pick('sourceFormat', t('f.sourceFormat'), ['hosts', 'adblock', 'plain'])}
        {b.num('refreshHours', t('f.refreshHours'), { min: 1, max: 720 })}
      </SimpleGrid>
      {p.id && !!p.d.sourceUrl && <ListRefresh {...p} />}
    </Stack>
  );
}

function DomainList(p: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  return (
    <Stack gap="xs">
      <Text size="xs" c="dimmed">{t('f.domainsHint')}</Text>
      <RowList ro={p.ro} rows={rowsOf(p.d, 'domains')} onChange={(r) => p.set('domains', r.map((x) => ({ domain: x.domain })))} addLabel={t('f.addDomain')} blank={() => ({ domain: '' })}
        render={(r, set, i) => <TextInput {...info('domain', t('f.domain'))} value={String(r.domain ?? '')} error={problem(`domains[${i}].domain`)} onChange={(e) => set('domain', e.currentTarget.value)} disabled={p.ro} style={{ flex: 1 }} />} />
    </Stack>
  );
}

function PhoneNumbers(p: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  return (
    <Stack gap="xs">
      <Text size="xs" c="dimmed">{t('f.numbersHint')}</Text>
      <RowList ro={p.ro} rows={rowsOf(p.d, 'numbers')} onChange={(r) => p.set('numbers', r)} addLabel={t('f.addNumber')} blank={() => ({ number: '', label: '' })}
        render={(r, set, i) => (
          <>
            <TextInput error={problem(`numbers[${i}].number`)} {...info('phone', t('f.number'))} value={String(r.number ?? '')} onChange={(e) => set('number', e.currentTarget.value)} disabled={p.ro} />
            <TextInput label={t('f.label')} value={String(r.label ?? '')} onChange={(e) => set('label', e.currentTarget.value)} disabled={p.ro} />
          </>
        )} />
    </Stack>
  );
}

function PlaceFields(p: FormProps) {
  const { t } = useTranslation();
  const problem = useProblem();
  const b = useBind(p);
  return (
    <Stack>
      {b.text('address', t('f.address'))}
      <SimpleGrid cols={{ base: 1, sm: 3 }}>
        <NumberInput error={problem('lat')} {...info('lat', t('f.lat'))} value={p.d.lat == null ? '' : Number(p.d.lat)} onChange={(v) => p.set('lat', typeof v === 'number' ? v : undefined)} min={-90} max={90} decimalScale={6} disabled={p.ro} />
        <NumberInput error={problem('lon')} {...info('lon', t('f.lon'))} value={p.d.lon == null ? '' : Number(p.d.lon)} onChange={(v) => p.set('lon', typeof v === 'number' ? v : undefined)} min={-180} max={180} decimalScale={6} disabled={p.ro} />
        {b.num('radiusM', t('f.radiusM'), { min: 50, max: 5000, step: 50 })}
      </SimpleGrid>
      <PlaceMap {...p} />
    </Stack>
  );
}
