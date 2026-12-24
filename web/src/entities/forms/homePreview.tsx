import { Avatar, Button, Group, Menu, SegmentedControl, Stack, Text } from '@mantine/core';
import { IconLock, IconPlus } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../../api/client';
import { BrandScene } from '../../brand/Brand';
import { info } from '../../help/help';
import { nameOf, useKnownApps } from '../../kit/AppField';
import { useEditor } from '../../kit/KtEditorStack';
import { KtFieldset } from '../../kit/KtFieldset';
import type { FormProps } from '../define';
import { useList, type Ent } from '../rest';
import type { Row } from './ui';

export interface HomeTile { id: string; label: string; /** Stays open whatever the time says. */ always: boolean }

/**
 * The apps that the linked groups put on the home screen, by name. As on the device, the first
 * group that has an app decides about it, and one that is always blocked never appears.
 */
export function homeTiles(items: Row[], groups: Ent[], names: Map<string, string>): HomeTile[] {
  const byId = new Map(groups.map((g) => [g.id, g]));
  const seen = new Map<string, HomeTile | null>();
  for (const i of items) {
    const g = i.kind === 'software' ? byId.get(String(i.softwareGroupId)) : undefined;
    for (const a of (g?.packages as Schemas['Package'][] | null | undefined) ?? []) {
      if (!seen.has(a.packageName)) seen.set(a.packageName, i.action === 'deny' ? null : { id: a.packageName, label: names.get(a.packageName) || a.packageName, always: i.action === 'allow' });
    }
  }
  return [...seen.values()].filter((x) => x !== null).sort((a, b) => a.label.localeCompare(b.label));
}

/** What the child sees on the home screen with this policy alone, now or with no time left. */
export function HomePreview({ p }: { p: FormProps }) {
  const { t } = useTranslation();
  const ed = useEditor();
  const [closed, setClosed] = useState(false);
  const groups = useList<Ent>('/software-groups', { os: 'android' }).data ?? [];
  const known = new Map(useKnownApps('android').map((a) => [a.package, nameOf(a)]));
  const items = (p.d.items as Row[] | null) ?? [];
  const settings = (p.d.settings as Record<string, unknown> | null) ?? {};
  const linked = groups.filter((g) => items.some((i) => i.kind === 'software' && i.softwareGroupId === g.id && i.action !== 'deny'));
  const tiles = homeTiles(items, groups, known).filter((x) => !closed || x.always || settings['home.closed_apps'] !== 'hide');
  return (
    <KtFieldset legend={t('home.preview')}>
      <Group justify="space-between" gap="xs">
        <SegmentedControl size="xs" value={closed ? 'closed' : 'open'} onChange={(v) => setClosed(v === 'closed')} data={[{ value: 'open', label: t('home.withTime') }, { value: 'closed', label: t('home.noTime') }]} />
        <Menu withinPortal zIndex={1100}>
          <Menu.Target><Button size="compact-sm" variant="light" leftSection={<IconPlus size={14} />} disabled={p.ro || !linked.length}>{t('home.addApp')}</Button></Menu.Target>
          <Menu.Dropdown>
            <Menu.Label>{t('home.toGroup')}</Menu.Label>
            {linked.map((g) => <Menu.Item key={g.id} onClick={() => ed.open('software-group', g.id)}>{g.name}</Menu.Item>)}
          </Menu.Dropdown>
        </Menu>
      </Group>
      <div className="kt-home" data-testid="home-preview">
        <BrandScene className="kt-home-scene" quiet />
        {tiles.length ? (
          <Group gap="md" align="flex-start" component="ul" p={0} m={0} style={{ listStyle: 'none' }}>
            {tiles.map((a) => {
              const off = closed && !a.always;
              return (
                <Stack key={a.id} component="li" gap={4} align="center" w={84}>
                  <div style={{ position: 'relative' }}>
                    <Avatar src={`/api/v1/apps/${encodeURIComponent(a.id)}/icon`} alt="" size={52} radius="md" variant="filled" style={off ? { filter: 'grayscale(1)', opacity: 0.5 } : undefined} imageProps={{ loading: 'lazy' }}>{/[\p{L}\p{N}]/u.exec(a.label)?.[0]?.toUpperCase()}</Avatar>
                    {off && <Avatar size={20} radius="xl" variant="filled" color="dark" pos="absolute" right={-4} bottom={-4} role="img" aria-label={t('home.closed')}><IconLock size={12} /></Avatar>}
                  </div>
                  <Text size="xs" ta="center" lineClamp={2} fw={500} style={{ overflowWrap: 'anywhere' }}>{a.label}</Text>
                </Stack>
              );
            })}
          </Group>
        ) : <Text size="sm">{t(linked.length ? 'home.nothing' : 'home.noGroups')}</Text>}
      </div>
      <Text size="xs" c="dimmed">{info('homePreview', t(settings['software.unmatched'] === 'deny' ? 'home.onlyGroups' : 'home.othersToo')).label}</Text>
    </KtFieldset>
  );
}
