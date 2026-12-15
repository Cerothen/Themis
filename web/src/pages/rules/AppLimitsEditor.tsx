import { ActionIcon, Button, Group, NumberInput, Select, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconTrash } from '@tabler/icons-react';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useAppCatalog, useAppGroups, useMe } from '../../api/hooks';
import { AppIcon } from '../../components/AppIcon';
import { fail } from './shared';

type AppLimit = Schemas['AppLimit'];

/** A child's daily limits per app or app group, on top of the schedule; without childId, everyone's. */
export function AppLimitsEditor({ childId, childName }: { childId?: string; childName?: string }) {
  const admin = useMe().data?.role === 'admin';
  const catalog = useAppCatalog();
  const groups = useAppGroups();
  const [items, setItems] = useState<AppLimit[] | null>(null);
  const [everyone, setEveryone] = useState<AppLimit[]>([]);
  useEffect(() => {
    setItems(null);
    unwrap(childId ? api.GET('/api/v1/children/{id}/app-limits', { params: { path: { id: childId } } }) : api.GET('/api/v1/everyone/app-limits'))
      .then((r) => setItems(r.items ?? []))
      .catch(fail);
    if (childId)
      unwrap(api.GET('/api/v1/everyone/app-limits'))
        .then((r) => setEveryone(r.items ?? []))
        .catch(fail);
  }, [childId]);
  if (!items) return null;

  const options = [
    {
      group: 'App groups',
      items: (groups.data?.items ?? []).map((g) => ({ value: 'g:' + g.id, label: g.name })),
    },
    {
      group: 'Apps',
      items: (catalog.data?.items ?? []).filter((a) => !a.system).map((a) => ({ value: 'p:' + a.package, label: a.label || a.package })),
    },
  ];
  const keyOf = (l: AppLimit) => (l.groupId ? 'g:' + l.groupId : 'p:' + (l.package ?? ''));
  const set = (i: number, l: AppLimit) => setItems(items.map((x, j) => (j === i ? l : x)));

  async function save() {
    try {
      const r = await unwrap(
        childId
          ? api.PUT('/api/v1/children/{id}/app-limits', { params: { path: { id: childId } }, body: { items: items! } })
          : api.PUT('/api/v1/everyone/app-limits', { body: { items: items! } }),
      );
      setItems(r.items ?? []);
      notifications.show({ color: 'green', message: 'Saved. Tablets pick it up at their next sync.' });
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Stack gap="sm">
      <Text size="sm" c="dimmed">
        Most minutes a day {childName ?? 'every child'} can spend in an app, or in an app group's apps together, whatever the schedule allows.
        Always-allowed apps are never limited. 0 minutes blocks it every day.
        {childId
          ? " Everyone's limits apply too; a limit here on the same app or group replaces everyone's."
          : " A child's own limit on the same app or group replaces this one."}
      </Text>
      {childId && everyone.length > 0 && (
        <Text size="xs" c="dimmed">
          Everyone's limits:{' '}
          {everyone
            .map(
              (l) =>
                `${l.package ? (catalog.data?.items ?? []).find((a) => a.package === l.package)?.label || l.package : (groups.data?.items ?? []).find((g) => g.id === l.groupId)?.name || 'group'} ${l.minutes} min`,
            )
            .join(', ')}
        </Text>
      )}
      {items.map((l, i) => (
        <Group key={i} gap="xs" wrap="nowrap">
          <Select
            searchable
            data={options}
            value={keyOf(l) === 'p:' ? null : keyOf(l)}
            placeholder="Pick an app or app group"
            onChange={(v) => v && set(i, { minutes: l.minutes, ...(v.startsWith('g:') ? { groupId: v.slice(2) } : { package: v.slice(2) }) })}
            leftSection={l.package ? <AppIcon pkg={l.package} size={20} /> : undefined}
            disabled={!admin}
            w={340}
          />
          <NumberInput
            value={l.minutes}
            onChange={(v) => set(i, { ...l, minutes: Number(v) || 0 })}
            min={0}
            max={1440}
            step={5}
            suffix=" min a day"
            disabled={!admin}
            w={160}
          />
          {admin && (
            <ActionIcon variant="subtle" color="red" aria-label="Remove" onClick={() => setItems(items.filter((_, j) => j !== i))}>
              <IconTrash size={16} />
            </ActionIcon>
          )}
        </Group>
      ))}
      {admin && (
        <Group justify="space-between">
          <Button variant="default" size="xs" onClick={() => setItems([...items, { package: '', minutes: 30 }])}>
            Add a limit
          </Button>
          <Button onClick={save} disabled={items.some((l) => !l.package && !l.groupId)}>
            Save
          </Button>
        </Group>
      )}
    </Stack>
  );
}
