import { Button, Group, NumberInput, Stack, Table, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useMe } from '../api/hooks';
import { ChildBadge } from '../components/ChildBadge';

type Bank = Schemas['TimeBank'];

const fmt = (s: number) => {
  const m = Math.floor(s / 60);
  return m >= 60 ? `${Math.floor(m / 60)} h ${m % 60} min` : `${m} min`;
};

function BankRow({ b, showChild, canEdit }: { b: Bank; showChild: boolean; canEdit: boolean }) {
  const qc = useQueryClient();
  const [minutes, setMinutes] = useState<number>(15);
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);
  async function change(sign: 1 | -1) {
    setBusy(true);
    try {
      const r = await unwrap(
        api.POST('/api/v1/children/{id}/time-bank', {
          params: { path: { id: b.childId } },
          body: { minutes: sign * minutes, note: note || undefined },
        }),
      );
      notifications.show({
        color: 'green',
        message: `${sign > 0 ? 'Added' : 'Removed'} ${minutes} min. The bank now holds ${fmt(r.seconds)}.`,
      });
      setNote('');
      qc.invalidateQueries({ queryKey: ['time-bank'] });
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    } finally {
      setBusy(false);
    }
  }
  return (
    <Table.Tr>
      {showChild && (
        <Table.Td>
          <ChildBadge childId={b.childId} />
        </Table.Td>
      )}
      <Table.Td>
        <Text fw={600}>{fmt(b.seconds)}</Text>
      </Table.Td>
      {canEdit && (
        <Table.Td>
          <Group gap="xs" wrap="nowrap">
            <NumberInput
              size="xs"
              aria-label="Minutes"
              value={minutes}
              onChange={(v) => setMinutes(Number(v) || 0)}
              min={0.25}
              max={1440}
              step={5}
              decimalScale={2}
              w={80}
            />
            <TextInput size="xs" placeholder="Note to the child" value={note} onChange={(e) => setNote(e.currentTarget.value)} w={160} />
            <Button size="xs" loading={busy} disabled={minutes <= 0} onClick={() => change(1)}>
              Add
            </Button>
            <Button size="xs" color="red" variant="light" loading={busy} disabled={minutes <= 0 || b.seconds <= 0} onClick={() => change(-1)}>
              Remove
            </Button>
          </Group>
        </Table.Td>
      )}
    </Table.Tr>
  );
}

/** Banked time per child (one bank shared by all their devices), with add and remove. */
export function TimeBankPanel({ childId }: { childId?: string }) {
  const role = useMe().data?.role;
  const canEdit = role === 'admin' || role === 'approver';
  const { data } = useQuery({
    queryKey: ['time-bank', childId ?? ''],
    queryFn: () => unwrap(api.GET('/api/v1/time-bank', { params: { query: { child: childId } } })).then((r) => r.items ?? []),
    refetchInterval: 60_000,
  });
  if (!data) return null;
  if (data.length === 0)
    return (
      <Text size="sm" c="dimmed">
        No children yet, so there is no bank to show.
      </Text>
    );
  return (
    <Stack gap="xs">
      <Text size="xs" c="dimmed">
        Unused earned time from windows set to use the bank is saved here, and the child chooses how much to use when a window runs out. Each child
        has one bank, shared by all their devices; time a device banks or uses shows here after it checks in.
      </Text>
      <Table.ScrollContainer minWidth={400}>
        <Table>
          <Table.Thead>
            <Table.Tr>
              {!childId && <Table.Th>Child</Table.Th>}
              <Table.Th>In the bank</Table.Th>
              {canEdit && <Table.Th>Change</Table.Th>}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {data.map((b) => (
              <BankRow key={b.childId} b={b} showChild={!childId} canEdit={canEdit} />
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
    </Stack>
  );
}
