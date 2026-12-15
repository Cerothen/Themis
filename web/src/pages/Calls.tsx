import { ActionIcon, Alert, Badge, Button, Group, SegmentedControl, Select, Stack, Switch, Table, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconAlertTriangle, IconTrash } from '@tabler/icons-react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useChildren, useMe } from '../api/hooks';
import { ChildBadge } from '../components/ChildBadge';
import { CsvButton } from '../components/CsvButton';

type Settings = Schemas['CallSettings'];
type Num = Schemas['CallNumber'];

const ALLOW = [
  { value: 'both', label: 'Calls both ways' },
  { value: 'incoming', label: 'Can call in only' },
  { value: 'outgoing', label: 'Can be called only' },
  { value: 'none', label: 'Blocked' },
];
const allowLabel = (v: string) => ALLOW.find((a) => a.value === v)?.label ?? v;

/** Call rules for everyone (no childId) or one child. */
export function CallRulesEditor({ childId }: { childId?: string }) {
  const admin = useMe().data?.role === 'admin';
  const qc = useQueryClient();
  const key = ['calls', childId ?? ''];
  const { data } = useQuery({
    queryKey: key,
    queryFn: () =>
      childId ? unwrap(api.GET('/api/v1/children/{id}/calls', { params: { path: { id: childId } } })) : unwrap(api.GET('/api/v1/everyone/calls')),
  });
  const [s, setS] = useState<Settings | null>(null);
  useEffect(() => setS(data ?? null), [data]);
  if (!s) return null;
  const set = (p: Partial<Settings>) => setS({ ...s, ...p });
  const nums = s.numbers ?? [];
  const setNum = (i: number, n: Partial<Num>) => set({ numbers: nums.map((x, j) => (j === i ? { ...x, ...n } : x)) });
  const own = !childId || !s.useEveryone;

  async function save() {
    try {
      const body: Settings = {
        restrictIncoming: s!.restrictIncoming,
        restrictOutgoing: s!.restrictOutgoing,
        allCalls: s!.allCalls,
        unknownCalls: s!.unknownCalls,
        numbers: nums.filter((n) => n.number.trim() !== ''),
        useEveryone: childId ? s!.useEveryone : undefined,
      };
      const r = childId
        ? await unwrap(api.PUT('/api/v1/children/{id}/calls', { params: { path: { id: childId } }, body }))
        : await unwrap(api.PUT('/api/v1/everyone/calls', { body }));
      qc.setQueryData(key, r);
      notifications.show({ color: 'green', message: 'Saved. Tablets pick it up at their next sync.' });
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    }
  }

  return (
    <Stack>
      <Alert icon={<IconAlertTriangle size={16} />} color="blue" variant="light">
        Emergency numbers (such as 911) always go through. After an emergency call, call rules are off on that phone for 2 hours and parents get an
        urgent notification. Only for tablets and phones with a SIM; Android 10 or later, after the one-time "screen calls" taps in the app's admin
        mode.
      </Alert>
      {childId && (
        <Switch
          label="Use everyone's call settings (this child's numbers below still add to everyone's list)"
          checked={!!s.useEveryone}
          disabled={!admin}
          onChange={(e) => set({ useEveryone: e.currentTarget.checked })}
        />
      )}
      {own && (
        <Group align="end">
          <Switch
            label="Restrict incoming calls"
            checked={s.restrictIncoming}
            disabled={!admin}
            onChange={(e) => set({ restrictIncoming: e.currentTarget.checked })}
          />
          <Switch
            label="Restrict outgoing calls"
            checked={s.restrictOutgoing}
            disabled={!admin}
            onChange={(e) => set({ restrictOutgoing: e.currentTarget.checked })}
          />
        </Group>
      )}
      {own && (
        <Group align="end">
          <Select
            label="All calls"
            description="Applies first"
            data={ALLOW}
            value={s.allCalls}
            disabled={!admin}
            allowDeselect={false}
            onChange={(v) => set({ allCalls: (v ?? 'both') as Settings['allCalls'] })}
            w={220}
          />
          <Select
            label="Unknown callers"
            description="Not in the phone's contacts, or hidden; applies next"
            data={ALLOW}
            value={s.unknownCalls}
            disabled={!admin}
            allowDeselect={false}
            onChange={(v) => set({ unknownCalls: (v ?? 'both') as Settings['unknownCalls'] })}
            w={260}
          />
        </Group>
      )}
      {!own && (
        <Text size="sm" c="dimmed">
          Everyone's settings: incoming {s.restrictIncoming ? 'restricted' : 'not restricted'}, outgoing{' '}
          {s.restrictOutgoing ? 'restricted' : 'not restricted'}; all calls: {allowLabel(s.allCalls)}; unknown callers: {allowLabel(s.unknownCalls)}.
        </Text>
      )}
      <Text size="sm" fw={500}>
        Specific numbers (apply last, so they win)
      </Text>
      {nums.map((n, i) => (
        <Group key={i} gap="xs">
          <TextInput placeholder="Number" value={n.number} disabled={!admin} onChange={(e) => setNum(i, { number: e.currentTarget.value })} w={170} />
          <TextInput
            placeholder="Name (optional)"
            value={n.label ?? ''}
            disabled={!admin}
            onChange={(e) => setNum(i, { label: e.currentTarget.value })}
            w={170}
          />
          <Select
            data={ALLOW}
            value={n.allow}
            disabled={!admin}
            allowDeselect={false}
            onChange={(v) => setNum(i, { allow: (v ?? 'both') as Num['allow'] })}
            w={190}
          />
          {admin && (
            <ActionIcon variant="subtle" color="red" aria-label="Remove number" onClick={() => set({ numbers: nums.filter((_, j) => j !== i) })}>
              <IconTrash size={16} />
            </ActionIcon>
          )}
        </Group>
      ))}
      {childId && (s.everyoneNumbers ?? []).length > 0 && (
        <Text size="xs" c="dimmed">
          Also from everyone's list:{' '}
          {(s.everyoneNumbers ?? []).map((n) => `${n.label || n.number} (${allowLabel(n.allow).toLowerCase()})`).join(', ')}. A number on this child's
          list replaces the same number there.
        </Text>
      )}
      {admin && (
        <Group>
          <Button variant="default" onClick={() => set({ numbers: [...nums, { number: '', label: '', allow: 'both' }] })}>
            Add a number
          </Button>
          <Button onClick={save}>Save</Button>
        </Group>
      )}
    </Stack>
  );
}

const DIR: Record<string, { label: string; color: string }> = {
  incoming: { label: 'Incoming', color: 'green' },
  outgoing: { label: 'Outgoing', color: 'blue' },
  missed: { label: 'Missed', color: 'yellow' },
  rejected: { label: 'Rejected', color: 'gray' },
  blocked: { label: 'Blocked', color: 'red' },
};

const dur = (s: number) => (s >= 60 ? `${Math.floor(s / 60)} min ${s % 60} s` : `${s} s`);

/** Calls made and received on phones and tablets with a SIM. */
export function CallReport() {
  const children = useChildren().data?.items ?? [];
  const [days, setDays] = useState('7');
  const [child, setChild] = useState('');
  const { data } = useQuery({
    queryKey: ['call-report', days, child],
    queryFn: () => unwrap(api.GET('/api/v1/reports/calls', { params: { query: { days: Number(days), child: child || undefined } } })),
  });
  const items = data?.items ?? [];
  return (
    <Stack>
      <Group>
        <SegmentedControl
          value={days}
          onChange={setDays}
          data={[
            { value: '1', label: 'Today' },
            { value: '7', label: '7 days' },
            { value: '30', label: '30 days' },
          ]}
        />
        <Select
          placeholder="Every child"
          clearable
          data={children.map((c) => ({ value: c.id, label: c.name }))}
          value={child || null}
          onChange={(v) => setChild(v ?? '')}
          w={180}
        />
        <CsvButton name="calls" rows={items.map((c) => ({ ...c, child: children.find((k) => k.id === c.childId)?.name ?? '' }))} />
      </Group>
      {items.length === 0 ? (
        <Text size="sm" c="dimmed">
          No calls in this period.
        </Text>
      ) : (
        <Table.ScrollContainer minWidth={600}>
          <Table striped>
            <Table.Thead>
              <Table.Tr>
                <Table.Th>When</Table.Th>
                <Table.Th>Child</Table.Th>
                <Table.Th>Device</Table.Th>
                <Table.Th>Number</Table.Th>
                <Table.Th>Call</Table.Th>
                <Table.Th>Length</Table.Th>
              </Table.Tr>
            </Table.Thead>
            <Table.Tbody>
              {items.map((c) => (
                <Table.Tr key={c.id}>
                  <Table.Td>
                    {new Date(c.startedAt).toLocaleString(undefined, {
                      weekday: 'short',
                      month: 'short',
                      day: 'numeric',
                      hour: 'numeric',
                      minute: '2-digit',
                    })}
                  </Table.Td>
                  <Table.Td>{c.childId ? <ChildBadge childId={c.childId} /> : '—'}</Table.Td>
                  <Table.Td>{c.deviceName}</Table.Td>
                  <Table.Td>
                    {c.label ? `${c.label} (${c.number})` : c.number || 'Hidden number'}
                    {c.emergency && (
                      <Badge color="red" ml="xs">
                        Emergency
                      </Badge>
                    )}
                  </Table.Td>
                  <Table.Td>
                    <Badge color={DIR[c.direction]?.color} variant="light">
                      {DIR[c.direction]?.label ?? c.direction}
                    </Badge>
                  </Table.Td>
                  <Table.Td>{c.durationSeconds > 0 ? dur(c.durationSeconds) : '—'}</Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Table.ScrollContainer>
      )}
    </Stack>
  );
}
