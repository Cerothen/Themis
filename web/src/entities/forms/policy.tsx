import { Alert, SimpleGrid, Stack, Tabs, Text } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import { tk } from '../../i18n';
import { useRegistry } from '../../api/hooks';
import { useRegistryText } from '../../lib/registryText';
import { KtFieldset } from '../../kit/KtFieldset';
import { KtSettingField } from '../../kit/KtSettingField';
import type { FormProps } from '../define';
import { useOptions } from '../rest';
import { LinkRows, useBind, type Row } from './ui';

interface ItemKind {
  kind: string;
  field: string;
  path: string;
  editor: string;
  label: string;
  actions?: string[];
  osScoped?: boolean;
}

const ITEM_KINDS: Record<string, ItemKind[]> = {
  time: [{ kind: 'schedule', field: 'scheduleId', path: '/schedules', editor: 'schedule', label: tk('f.schedules') }],
  software: [{ kind: 'software', field: 'softwareGroupId', path: '/software-groups', editor: 'software-group', label: tk('f.softwareGroups'), actions: ['allow', 'deny', 'limit'], osScoped: true }],
  web: [{ kind: 'domain', field: 'domainGroupId', path: '/domain-groups', editor: 'domain-group', label: tk('f.domainGroups'), actions: ['allow', 'deny'] }],
  calling: [{ kind: 'phone', field: 'phoneGroupId', path: '/phone-groups', editor: 'phone-group', label: tk('f.phoneGroups'), actions: ['allow', 'deny'] }],
  hardware: [{ kind: 'hardware', field: 'hardwareGroupId', path: '/hardware-groups', editor: 'hardware-group', label: tk('f.hardwareGroups'), osScoped: true }],
  wifi: [{ kind: 'wifi', field: 'wifiGroupId', path: '/wifi-groups', editor: 'wifi-group', label: tk('f.wifiGroups') }],
  places: [{ kind: 'place', field: 'placeId', path: '/places', editor: 'place', label: tk('f.placesLinked'), actions: ['arrive', 'leave', 'both'] }],
};

function ItemLinks({ p, k, os }: { p: FormProps; k: ItemKind; os?: string }) {
  const { t } = useTranslation();
  const opts = useOptions(k.path, undefined, k.osScoped && os ? { os } : undefined);
  const items = (p.d.items as Row[] | null) ?? [];
  const mine = items.filter((i) => i.kind === k.kind);
  return (
    <KtFieldset legend={t(k.label)}>
      <Text size="xs" c="dimmed">{t('f.firstMatchWins')}</Text>
      <LinkRows
        ro={p.ro}
        field={k.field}
        kind={k.editor}
        options={opts}
        actions={k.actions?.map((a) => ({ value: a, label: t(`f.act.${a}`) }))}
        rows={mine}
        onChange={(rows) => p.set('items', [...items.filter((i) => i.kind !== k.kind), ...rows.map((r) => ({ action: '', limitMinutes: 0, ...r, kind: k.kind }))])}
      />
    </KtFieldset>
  );
}

/** Policy editor: tabs, sections and fields all come from the settings registry; linked groups sit on the tab they belong to. */
export function PolicyForm(p: FormProps) {
  const { t } = useTranslation();
  const word = useRegistryText();
  const b = useBind(p);
  const reg = useRegistry().data;
  const kind = String(p.d.kind ?? 'child');
  const os = kind === 'device' ? String(p.d.os ?? 'android') : undefined;
  const settings = (p.d.settings as Record<string, unknown> | null) ?? {};
  const setSetting = (key: string, v: unknown) => {
    const next = { ...settings };
    if (v === undefined) delete next[key];
    else next[key] = v;
    p.set('settings', next);
  };
  const isNew = !p.id;
  const tabs = (reg?.tabs ?? [])
    .map((tab) => ({
      tab,
      settings: (reg?.settings ?? []).filter((s) => s.tab === tab.id && (!os || (s.os ?? []).includes(os))),
      links: ITEM_KINDS[tab.id] ?? [],
    }))
    .filter((x) => x.settings.length || x.links.length);
  return (
    <Stack>
      {isNew && (
        <SimpleGrid cols={{ base: 1, sm: 2 }}>
          {b.pick('kind', t('f.policyKind'), [{ value: 'child', label: t('f.childPolicy') }, { value: 'device', label: t('f.devicePolicy') }])}
          {kind === 'device' && b.pick('os', t('f.os'), ['android', 'ios', 'windows', 'macos'].map((o) => ({ value: o, label: t(`os.${o}`) })))}
        </SimpleGrid>
      )}
      {p.d.isDefault ? <Alert color="blue" variant="light">{t('f.defaultPolicyHint')}</Alert> : <Text size="sm" c="dimmed">{t('f.unsetHint')}</Text>}
      {tabs.length > 0 && (
        <Tabs defaultValue={tabs[0].tab.id} keepMounted={false}>
          <Tabs.List mb="md" style={{ overflowX: 'auto', flexWrap: 'nowrap' }}>
            {tabs.map((x) => <Tabs.Tab key={x.tab.id} value={x.tab.id}>{word(x.tab.name)}</Tabs.Tab>)}
          </Tabs.List>
          {tabs.map((x) => {
            const sections = [...new Set(x.settings.map((s) => s.section))];
            return (
              <Tabs.Panel key={x.tab.id} value={x.tab.id}>
                <Stack>
                  {x.links.map((k) => <ItemLinks key={k.kind} p={p} k={k} os={os} />)}
                  {sections.map((sec) => (
                    <KtFieldset key={sec} legend={word(sec)}>
                      {x.settings.filter((s) => s.section === sec).map((s) => (
                        <KtSettingField key={s.key} setting={s} os={os} value={settings[s.key]} onChange={(v) => setSetting(s.key, v)} disabled={p.ro} />
                      ))}
                    </KtFieldset>
                  ))}
                </Stack>
              </Tabs.Panel>
            );
          })}
        </Tabs>
      )}
    </Stack>
  );
}
