import { Alert, Checkbox, Group, NumberInput, SegmentedControl, Select, SimpleGrid, Stack, Text, TextInput } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { useRegistry } from '../../api/hooks';
import { tk } from '../../i18n';
import { useRegistryText } from '../../lib/registryText';
import { KtFieldset } from '../../kit/KtFieldset';
import type { FormProps } from '../define';
import { useOptions } from '../rest';
import { LinkRows, RowList, useBind, type Row } from './ui';

const OS = ['android', 'ios', 'windows', 'macos'];
const osOptions = (t: (k: string) => string) => OS.map((o) => ({ value: o, label: t(`os.${o}`) }));
const rowsOf = (d: FormProps['d'], k: string) => (d[k] as Row[] | null) ?? [];

import { ListRefresh } from './listRefresh';
import { PlaceMap } from './place';
export function SoftwareForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>{b.pick('os', t('f.os'), osOptions(t))}</SimpleGrid>
      <KtFieldset legend={t('f.apps')}>
        {p.d.os === 'windows' && <Text size="xs" c="dimmed">{t('f.packagesHintPc')}</Text>}
        <RowList ro={p.ro} rows={rowsOf(p.d, 'packages')} onChange={(r) => p.set('packages', r)} blank={() => ({ packageName: '' })} addLabel={t('f.addApp')}
          render={(r, set) => <TextInput label={t(p.d.os === 'windows' ? 'f.programName' : 'f.packageName')} value={String(r.packageName ?? '')} onChange={(e) => set('packageName', e.currentTarget.value)} disabled={p.ro} style={{ flex: 1 }} />} />
      </KtFieldset>
    </Stack>
  );
}

export function HardwareForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const reg = useRegistryText();
  const registry = useRegistry().data;
  const os = String(p.d.os ?? 'android');
  const features = (registry?.hardware ?? []).filter((f) => f.os === os);
  const items = rowsOf(p.d, 'features');
  const action = (id: string) => (items.find((x) => x.featureId === id)?.action as string | undefined) ?? '';
  const setAction = (id: string, a: string) => p.set('features', [...items.filter((x) => x.featureId !== id), ...(a ? [{ featureId: id, action: a }] : [])]);
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>{b.pick('os', t('f.os'), osOptions(t))}</SimpleGrid>
      <KtFieldset legend={t('f.features')}>
        <Text size="xs" c="dimmed">{t('f.hardwareHint')}</Text>
        {features.map((f) => (
          <Group key={f.id} justify="space-between" wrap="nowrap">
            <Text size="sm">{reg(f.name)}</Text>
            <SegmentedControl size="xs" disabled={p.ro} value={action(f.id)} onChange={(v) => setAction(f.id, v)}
              data={[{ value: '', label: t('settings.unset') }, { value: 'allow', label: t('f.allow') }, { value: 'block', label: t('f.block') }]} />
          </Group>
        ))}
      </KtFieldset>
    </Stack>
  );
}

export function WifiForm(p: FormProps) {
  const { t } = useTranslation();
  return (
    <KtFieldset legend={t('f.networks')}>
      <Text size="xs" c="dimmed">{t('f.wifiHint')}</Text>
      <RowList ordered ro={p.ro} rows={rowsOf(p.d, 'networks')} onChange={(r) => p.set('networks', r)} addLabel={t('f.addNetwork')}
        blank={() => ({ ssid: '', action: 'add', security: 'wpa2', hidden: false, autoJoin: true })}
        render={(r, set) => (
          <>
            <TextInput label={t('f.ssid')} value={String(r.ssid ?? '')} onChange={(e) => set('ssid', e.currentTarget.value)} disabled={p.ro} maxLength={32} />
            <SegmentedControl size="xs" disabled={p.ro} value={String(r.action)} onChange={(v) => set('action', v)} data={[{ value: 'add', label: t('f.wifiAdd') }, { value: 'allow', label: t('f.allow') }, { value: 'block', label: t('f.block') }]} />
            {r.action === 'add' && (
              <>
                <SegmentedControl size="xs" disabled={p.ro} value={String(r.security)} onChange={(v) => set('security', v)} data={['open', 'wpa2', 'wpa3', 'wpa2_wpa3']} />
                {r.security !== 'open' && (
                  <TextInput label={t('f.password')} type="password" disabled={p.ro} value={r.password === undefined ? '' : String(r.password)} placeholder={r.hasPassword ? t('f.passwordKept') : ''} onChange={(e) => set('password', e.currentTarget.value)} />
                )}
                <Checkbox label={t('f.hidden')} checked={!!r.hidden} onChange={(e) => set('hidden', e.currentTarget.checked)} disabled={p.ro} />
                <Checkbox label={t('f.autoJoin')} checked={!!r.autoJoin} onChange={(e) => set('autoJoin', e.currentTarget.checked)} disabled={p.ro} />
              </>
            )}
          </>
        )} />
    </KtFieldset>
  );
}

const DAYS = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];

export function ScheduleForm(p: FormProps) {
  const { t } = useTranslation();
  const earnings = useOptions('/earnings');
  const software = useOptions('/software-groups');
  const holidays = useOptions('/holidays');
  return (
    <Stack>
      <KtFieldset legend={t('f.windows')}>
        <Text size="xs" c="dimmed">{t('f.windowsHint')}</Text>
        <RowList ordered ro={p.ro} rows={rowsOf(p.d, 'windows')} onChange={(r) => p.set('windows', r)} addLabel={t('f.addWindow')}
          blank={() => ({ daysMask: 127, start: '08:00', end: '20:00', mode: 'time_limited', limitMinutes: 120, earningAllowed: false, allowBank: false, lockStatusBar: false })}
          render={(r, set) => {
            const mask = Number(r.daysMask ?? 0);
            const mode = String(r.mode);
            return (
              <Stack gap="xs" style={{ flex: 1 }}>
                <Group gap="xs">
                  {DAYS.map((n, i) => (
                    <Checkbox key={n} size="xs" label={t(`day.${n}`)} disabled={p.ro} checked={!!(mask & (1 << i))} onChange={(e) => set('daysMask', e.currentTarget.checked ? mask | (1 << i) : mask & ~(1 << i))} />
                  ))}
                </Group>
                <Group gap="xs" align="flex-end">
                  <TextInput type="time" label={t('f.start')} value={String(r.start ?? '')} onChange={(e) => set('start', e.currentTarget.value)} disabled={p.ro} w={120} />
                  <TextInput type="time" label={t('f.end')} value={r.end === '24:00' ? '00:00' : String(r.end ?? '')} onChange={(e) => set('end', e.currentTarget.value)} disabled={p.ro} w={120} />
                  <SegmentedControl size="xs" disabled={p.ro} value={mode} onChange={(v) => set('mode', v)} data={[{ value: 'unlimited', label: t('f.unlimited') }, { value: 'time_limited', label: t('f.timeLimited') }, { value: 'no_access', label: t('f.noAccess') }]} />
                  {mode === 'time_limited' && <NumberInput label={t('f.limitMinutes')} min={0} max={1440} value={Number(r.limitMinutes ?? 0)} onChange={(v) => set('limitMinutes', Number(v) || 0)} disabled={p.ro} w={110} />}
                </Group>
                <Checkbox label={t('f.canEarn')} disabled={p.ro || mode === 'no_access'} checked={mode !== 'no_access' && !!r.earningAllowed} onChange={(e) => set('earningAllowed', e.currentTarget.checked)} />
                {mode !== 'no_access' && !!r.earningAllowed && (
                  <Select label={t('f.earning')} description={t('f.earningOverrideHint')} error={r.earningId ? undefined : t('f.chooseEarning')} data={earnings} value={(r.earningId as string | undefined) ?? null} onChange={(v) => set('earningId', v ?? undefined)} disabled={p.ro} />
                )}
                {mode === 'time_limited' && <Checkbox label={t('f.allowBank')} disabled={p.ro} checked={!!r.allowBank} onChange={(e) => set('allowBank', e.currentTarget.checked)} />}
                {mode === 'time_limited' && !!r.earningAllowed && !r.allowBank && <Alert color="yellow" variant="light">{t('f.bankWarning')}</Alert>}
                {mode === 'no_access' && (
                  <>
                    <Checkbox label={t('f.lockStatusBar')} disabled={p.ro} checked={!!r.lockStatusBar} onChange={(e) => set('lockStatusBar', e.currentTarget.checked)} />
                    <Text size="xs" c="dimmed">{t('f.allowedAppsNoAccess')}</Text>
                    <Select aria-label={t('f.allowedApps')} placeholder={t('f.noneOption')} data={software} value={(r.softwareGroupId as string | undefined) ?? null} onChange={(v) => set('softwareGroupId', v ?? undefined)} clearable disabled={p.ro} />
                  </>
                )}
              </Stack>
            );
          }} />
      </KtFieldset>
      <KtFieldset legend={t('f.holidays')}>
        <Text size="xs" c="dimmed">{t('f.holidaysHint')}</Text>
        <LinkRows ro={p.ro} field="holidayId" kind="holiday" options={holidays} rows={rowsOf(p.d, 'holidays')} onChange={(r) => p.set('holidays', r.map((x) => ({ holidayId: x.holidayId })))} />
      </KtFieldset>
    </Stack>
  );
}

export const BEHAVIORS = [{ id: 'as_day', label: tk('f.asDay') }, { id: 'unlimited', label: tk('f.unlimited') }, { id: 'no_access', label: tk('f.noAccess') }];

export function HolidayForm(p: FormProps) {
  const { t } = useTranslation();
  const asDay = p.d.behavior === 'as_day';
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <TextInput type="date" label={t('f.startDate')} value={String(p.d.startDate ?? '')} onChange={(e) => p.set('startDate', e.currentTarget.value)} disabled={p.ro} />
        <TextInput type="date" label={t('f.endDate')} value={String(p.d.endDate ?? '')} onChange={(e) => p.set('endDate', e.currentTarget.value)} disabled={p.ro} />
        <Select label={t('f.behavior')} disabled={p.ro} allowDeselect={false} value={String(p.d.behavior)} data={BEHAVIORS.map((x) => ({ value: x.id, label: t(x.label) }))}
          onChange={(v) => { p.set('behavior', v); p.set('weekday', v === 'as_day' ? 1 : 0); }} />
        {asDay && <Select label={t('f.weekday')} disabled={p.ro} allowDeselect={false} value={String(p.d.weekday)} data={DAYS.map((n, i) => ({ value: String(i + 1), label: t(`day.${n}`) }))} onChange={(v) => p.set('weekday', Number(v))} />}
      </SimpleGrid>
      <Text size="xs" c="dimmed">{t('f.holidayHint')}</Text>
    </Stack>
  );
}

export function DomainForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const own = rowsOf(p.d, 'domains').filter((r) => !r.fromSource);
  return (
    <Stack>
      <KtFieldset legend={t('f.selfUpdating')}>
        {b.text('sourceUrl', t('f.sourceUrl'), { placeholder: 'https://' })}
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          {b.pick('sourceFormat', t('f.sourceFormat'), ['hosts', 'adblock', 'plain'])}
          {b.num('refreshHours', t('f.refreshHours'), { min: 1, max: 720 })}
        </SimpleGrid>
        {p.id && !!p.d.sourceUrl && <ListRefresh {...p} />}
      </KtFieldset>
      <KtFieldset legend={t('f.domains')}>
        <Text size="xs" c="dimmed">{t('f.domainsHint')}</Text>
        <RowList ro={p.ro} rows={own} onChange={(r) => p.set('domains', r.map((x) => ({ domain: x.domain })))} addLabel={t('f.addDomain')} blank={() => ({ domain: '' })}
          render={(r, set) => <TextInput label={t('f.domain')} value={String(r.domain ?? '')} onChange={(e) => set('domain', e.currentTarget.value)} disabled={p.ro} style={{ flex: 1 }} />} />
      </KtFieldset>
    </Stack>
  );
}

export function PhoneForm(p: FormProps) {
  const { t } = useTranslation();
  return (
    <KtFieldset legend={t('f.numbers')}>
      <Text size="xs" c="dimmed">{t('f.numbersHint')}</Text>
      <RowList ro={p.ro} rows={rowsOf(p.d, 'numbers')} onChange={(r) => p.set('numbers', r)} addLabel={t('f.addNumber')} blank={() => ({ number: '', label: '' })}
        render={(r, set) => (
          <>
            <TextInput label={t('f.number')} value={String(r.number ?? '')} onChange={(e) => set('number', e.currentTarget.value)} disabled={p.ro} />
            <TextInput label={t('f.label')} value={String(r.label ?? '')} onChange={(e) => set('label', e.currentTarget.value)} disabled={p.ro} />
          </>
        )} />
    </KtFieldset>
  );
}

export function PlaceForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  return (
    <Stack>
      {b.text('address', t('f.address'))}
      <SimpleGrid cols={{ base: 1, sm: 3 }}>
        <NumberInput label={t('f.lat')} value={p.d.lat == null ? '' : Number(p.d.lat)} onChange={(v) => p.set('lat', typeof v === 'number' ? v : undefined)} min={-90} max={90} decimalScale={6} disabled={p.ro} />
        <NumberInput label={t('f.lon')} value={p.d.lon == null ? '' : Number(p.d.lon)} onChange={(v) => p.set('lon', typeof v === 'number' ? v : undefined)} min={-180} max={180} decimalScale={6} disabled={p.ro} />
        {b.num('radiusM', t('f.radiusM'), { min: 50, max: 5000, step: 50 })}
      </SimpleGrid>
      <PlaceMap {...p} />
    </Stack>
  );
}
