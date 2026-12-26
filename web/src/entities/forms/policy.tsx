import { Alert, Group, SimpleGrid, Stack, Text } from '@mantine/core';
import type { TFunction } from 'i18next';
import { useTranslation } from 'react-i18next';
import { tk } from '../../i18n';
import { useRegistry } from '../../api/hooks';
import { useRegistryText } from '../../lib/registryText';
import { KtFieldset } from '../../kit/KtFieldset';
import { useProblem, type FormTab } from '../../kit/KtFormState';
import { KtSettingField, type Setting } from '../../kit/KtSettingField';
import { triggerProblems, type Trigger } from '../../lib/triggers';
import { rules } from '../../lib/validate';
import { partAt } from '../../lib/problems';
import { Info } from '../../help/help';
import type { FormProps } from '../define';
import { useOptions } from '../rest';
import { HomePreview } from './homePreview';
import { TriggerEditor } from './triggers';
import { LinkRows, useBind, type Row } from './ui';

interface ItemKind {
  kind: string;
  field: string;
  path: string;
  editor: string;
  label: string;
  actions?: string[];
  /** Texts of actions that mean more here than elsewhere, with an explanation of each under the heading. */
  explained?: Record<string, string>;
  osScoped?: boolean;
}

const ITEM_KINDS: Record<string, ItemKind[]> = {
  time: [{ kind: 'schedule', field: 'scheduleId', path: '/schedules', editor: 'schedule', label: tk('f.schedules') }],
  software: [{ kind: 'software', field: 'softwareGroupId', path: '/software-groups', editor: 'software-group', label: tk('f.softwareGroups'), actions: ['schedule', 'allow', 'limit', 'deny'], explained: { schedule: 'schedule', allow: 'always', limit: 'limit', deny: 'deny' }, osScoped: true }],
  web: [{ kind: 'domain', field: 'domainGroupId', path: '/domain-groups', editor: 'domain-group', label: tk('f.domainGroups'), actions: ['allow', 'deny'] }],
  calling: [{ kind: 'phone', field: 'phoneGroupId', path: '/phone-groups', editor: 'phone-group', label: tk('f.phoneGroups'), actions: ['allow', 'deny'] }],
  hardware: [{ kind: 'hardware', field: 'hardwareGroupId', path: '/hardware-groups', editor: 'hardware-group', label: tk('f.hardwareGroups'), osScoped: true }],
  wifi: [{ kind: 'wifi', field: 'wifiGroupId', path: '/wifi-groups', editor: 'wifi-group', label: tk('f.wifiGroups') }],
  places: [{ kind: 'place', field: 'placeId', path: '/places', editor: 'place', label: tk('f.placesLinked'), actions: ['arrive', 'leave', 'both'] }],
};

function ItemLinks({ p, k, os }: { p: FormProps; k: ItemKind; os?: string }) {
  const { t } = useTranslation();
  const opts = useOptions(k.path, undefined, k.osScoped && os ? { os } : undefined, (e) => {
    const parts = k.osScoped ? [t(`os.${String(e.os)}`)] : [];
    if (k.kind === 'hardware') parts.push(...hardwareCount(t, e.features));
    return parts.join(' · ');
  });
  const items = (p.d.items as Row[] | null) ?? [];
  const mine = items.filter((i) => i.kind === k.kind);
  return (
    <KtFieldset legend={k.explained ? <Group gap={2} wrap="nowrap" component="span">{t(k.label)}<Info id="softwareAction" /></Group> : t(k.label)}>
      <Text size="xs" c="dimmed">{t('f.firstMatchWins')}</Text>
      {k.explained && (
        <Stack gap={2} my="xs">
          {Object.values(k.explained).map((a) => <Text key={a} size="xs"><b>{t(`f.act.${a}`)}:</b> {t(`f.actHint.${a}`)}</Text>)}
        </Stack>
      )}
      <LinkRows
        ro={p.ro}
        field={k.field}
        kind={k.editor}
        options={opts}
        actions={k.actions?.map((a) => ({ value: a, label: t(`f.act.${k.explained?.[a] ?? a}`) }))}
        rows={mine}
        at={(r) => `items[${items.indexOf(items.find((x) => x.kind === k.kind && x[k.field] === r[k.field])!)}]`}
        onChange={(rows) => p.set('items', [...items.filter((i) => i.kind !== k.kind), ...rows.map((r) => ({ action: '', limitMinutes: 0, ...r, kind: k.kind }))])}
      />
    </KtFieldset>
  );
}

/** What a hardware group does, at a glance; features it leaves alone don't count. */
export function hardwareCount(t: TFunction, features: unknown): string[] {
  const l = (features as { action: string }[] | null) ?? [];
  return [t('f.allowCount', { n: l.filter((x) => x.action === 'allow').length }), t('f.blockCount', { n: l.filter((x) => x.action === 'block').length })];
}

/** Which kind of policy this is; fixed once it is saved. */
export function PolicyKind(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  if (p.id) return null;
  return (
    <SimpleGrid cols={{ base: 1, sm: 2 }}>
      {b.pick('kind', t('f.policyKind'), [{ value: 'child', label: t('f.childPolicy') }, { value: 'device', label: t('f.devicePolicy') }], { info: 'policyKind' })}
      {p.d.kind === 'device' && b.pick('os', t('f.os'), ['android', 'ios', 'windows', 'macos'].map((o) => ({ value: o, label: t(`os.${o}`) })))}
    </SimpleGrid>
  );
}

function Section({ p, settings, name, os }: { p: FormProps; settings: Setting[]; name: string; os?: string }) {
  const word = useRegistryText();
  const problem = useProblem();
  const values = (p.d.settings as Record<string, unknown> | null) ?? {};
  const change = (key: string, v: unknown) => {
    const next = { ...values };
    if (v === undefined) delete next[key];
    else next[key] = v;
    p.set('settings', next);
  };
  return (
    <KtFieldset legend={word(name)}>
      <Stack gap="lg">
        {settings.map((s) => <KtSettingField key={s.key} setting={s} os={os} value={values[s.key]} onChange={(v) => change(s.key, v)} disabled={p.ro} always={!!p.d.isDefault} error={problem(`settings.${s.key}`)} />)}
      </Stack>
    </KtFieldset>
  );
}

/** An app that is named by hand must at least look like one, and triggers must be complete. */
export function policyProblems(d: FormProps['d']) {
  const path = 'home.handover_app';
  const code = rules.androidApp(String((d.settings as Record<string, unknown> | null)?.[path] ?? ''));
  return [...(code ? [{ path: `settings.${path}`, code }] : []), ...triggerProblems(d.triggers as Trigger | undefined)];
}

/** Whether this kind of policy has the setting. */
const inKind = (s: Setting, kind: string) => !s.kinds?.length || s.kinds.includes(kind);

/** The policy's tabs, sections and fields all come from the settings registry; linked groups sit on the tab they belong to. */
export function usePolicyTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  const word = useRegistryText();
  const reg = useRegistry().data;
  const os = p.d.kind === 'device' ? String(p.d.os ?? 'android') : undefined;
  const triggers: FormTab[] = p.d.isDefault ? [] : [{ id: 'triggers', label: t('trg.tab'), fields: ['triggers'], aside: true, content: () => <TriggerEditor p={p} /> }];
  return [...triggers, ...(reg?.tabs ?? [])
    .map((tab) => ({ tab, settings: (reg?.settings ?? []).filter((s) => s.tab === tab.id && inKind(s, String(p.d.kind)) && (!os || (s.os ?? []).includes(os))), links: ITEM_KINDS[tab.id] ?? [] }))
    .filter((x) => x.settings.length || x.links.length)
    .map((x): FormTab => {
      const keys = x.settings.map((s) => s.key);
      const kinds = x.links.map((k) => k.kind);
      const mine = (d: FormProps['d']) => ((d.items as Row[] | null) ?? []).filter((i) => kinds.includes(String(i.kind)));
      return {
        id: x.tab.id,
        label: word(x.tab.name),
        group: x.tab.group && word(x.tab.group),
        short: x.tab.short && word(x.tab.short),
        part: {
          of: (d) => [keys.map((k) => (d.settings as Record<string, unknown> | null)?.[k]), mine(d)],
          has: (path, d) => keys.some((k) => path === `settings.${k}`) || kinds.includes(String((partAt(d, path) as Row | undefined)?.kind)) && path.startsWith('items['),
        },
        content: () => (
          <Stack>
            {p.d.isDefault ? <Alert color="blue" variant="light">{t('f.defaultPolicyHint')}</Alert> : <Text size="sm" c="dimmed">{t('f.unsetHint')}</Text>}
            {x.tab.id === 'home' && <HomePreview p={p} />}
            {x.links.map((k) => <ItemLinks key={k.kind} p={p} k={k} os={os} />)}
            {[...new Set(x.settings.map((s) => s.section))].map((sec) => <Section key={sec} p={p} name={sec} os={os} settings={x.settings.filter((s) => s.section === sec)} />)}
          </Stack>
        ),
      };
    })];
}
