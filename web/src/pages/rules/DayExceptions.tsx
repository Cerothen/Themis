import { ActionIcon, Badge, Button, Group, Modal, Select, Stack, Table, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconPencil, IconTrash } from '@tabler/icons-react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useChildren, useMe } from '../../api/hooks';
import { ChildBadge } from '../../components/ChildBadge';
import { fail } from './shared';

type DayException = Schemas['DayException'];

const WEEKDAYS = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday'];

const describe = (e: DayException) =>
  e.kind === 'as_day' ? `Rules of a ${WEEKDAYS[(e.weekday ?? 1) - 1]}` : e.kind === 'unlimited' ? 'No limit all day' : 'No access all day';

const dates = (e: DayException) => {
  const f = (d: string) => new Date(d + 'T12:00:00').toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' });
  return e.start === e.end ? f(e.start) : `${f(e.start)} – ${f(e.end)}`;
};

/** Holidays and other exception days, for every child or one child. */
export function DayExceptions() {
  const admin = useMe().data?.role === 'admin';
  const children = useChildren().data?.items ?? [];
  const qc = useQueryClient();
  const [past, setPast] = useState(false);
  const [editing, setEditing] = useState<DayException | null>(null);
  const { data } = useQuery({
    queryKey: ['day-exceptions', past],
    queryFn: () => unwrap(api.GET('/api/v1/day-exceptions', { params: { query: { past } } })),
  });
  const items = data?.items ?? [];
  const refresh = () => qc.invalidateQueries({ queryKey: ['day-exceptions'] });

  async function remove(e: DayException) {
    try {
      await unwrap(api.DELETE('/api/v1/day-exceptions/{id}', { params: { path: { id: e.id } } }));
      refresh();
    } catch (err) {
      fail(err);
    }
  }

  return (
    <Stack>
      <Text size="sm" c="dimmed">
        On these days the tablets use another weekday's windows (a school holiday that runs like a Saturday), or no limit or no access all day. A
        child's own entry wins over one for every child.
      </Text>
      {items.length > 0 && (
        <Table>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Name</Table.Th>
              <Table.Th>Dates</Table.Th>
              <Table.Th>For</Table.Th>
              <Table.Th>Rules</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {items.map((e) => (
              <Table.Tr key={e.id}>
                <Table.Td>{e.name || '—'}</Table.Td>
                <Table.Td>{dates(e)}</Table.Td>
                <Table.Td>{e.childId ? <ChildBadge childId={e.childId} /> : <Badge variant="light">Every child</Badge>}</Table.Td>
                <Table.Td>{describe(e)}</Table.Td>
                <Table.Td>
                  {admin && (
                    <Group gap={4} justify="flex-end" wrap="nowrap">
                      <ActionIcon variant="subtle" aria-label="Edit" onClick={() => setEditing(e)}>
                        <IconPencil size={16} />
                      </ActionIcon>
                      <ActionIcon variant="subtle" color="red" aria-label="Remove" onClick={() => remove(e)}>
                        <IconTrash size={16} />
                      </ActionIcon>
                    </Group>
                  )}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
      <Group justify="space-between">
        <Button variant="subtle" size="xs" onClick={() => setPast(!past)}>
          {past ? 'Hide past days' : 'Show past days'}
        </Button>
        {admin && (
          <Button
            onClick={() => {
              const today = new Date().toLocaleDateString('en-CA');
              setEditing({ id: '', name: '', start: today, end: today, kind: 'as_day', weekday: 6 });
            }}
          >
            Add a holiday
          </Button>
        )}
      </Group>
      <ExceptionForm
        value={editing}
        kids={children}
        onClose={() => setEditing(null)}
        onSaved={() => {
          setEditing(null);
          refresh();
          notifications.show({ color: 'green', message: 'Saved. Tablets pick it up at their next sync.' });
        }}
      />
    </Stack>
  );
}

function ExceptionForm({
  value,
  kids,
  onClose,
  onSaved,
}: {
  value: DayException | null;
  kids: { id: string; name: string }[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const [e, setE] = useState<DayException | null>(null);
  const [lastKey, setLastKey] = useState<string | null>(null);
  const key = value ? value.id || 'new' : null;
  if (key !== lastKey) {
    setLastKey(key);
    setE(value);
  }
  async function save() {
    if (!e) return;
    try {
      const body = { ...e, childId: e.childId || undefined, weekday: e.kind === 'as_day' ? e.weekday : undefined };
      if (e.id) await unwrap(api.PUT('/api/v1/day-exceptions/{id}', { params: { path: { id: e.id } }, body }));
      else await unwrap(api.POST('/api/v1/day-exceptions', { body }));
      onSaved();
    } catch (err) {
      fail(err);
    }
  }
  return (
    <Modal opened={value != null} onClose={onClose} title={e?.id ? 'Change holiday' : 'Add a holiday'}>
      {e && (
        <Stack>
          <TextInput label="Name" placeholder="Winter break" value={e.name} onChange={(x) => setE({ ...e, name: x.currentTarget.value })} />
          <Group grow>
            <TextInput
              type="date"
              label="First day"
              value={e.start}
              onChange={(x) => setE({ ...e, start: x.currentTarget.value, end: e.end < x.currentTarget.value ? x.currentTarget.value : e.end })}
            />
            <TextInput type="date" label="Last day" value={e.end} onChange={(x) => setE({ ...e, end: x.currentTarget.value })} />
          </Group>
          <Select
            label="For"
            data={[{ value: '', label: 'Every child' }, ...kids.map((c) => ({ value: c.id, label: c.name }))]}
            value={e.childId ?? ''}
            onChange={(v) => setE({ ...e, childId: v || undefined })}
            allowDeselect={false}
          />
          <Select
            label="Rules on these days"
            data={[
              ...WEEKDAYS.map((d, i) => ({ value: 'as_day:' + (i + 1), label: `Same as a ${d}` })),
              { value: 'unlimited', label: 'No limit all day' },
              { value: 'no_access', label: 'No access all day' },
            ]}
            value={e.kind === 'as_day' ? 'as_day:' + e.weekday : e.kind}
            onChange={(v) => {
              if (!v) return;
              if (v.startsWith('as_day:')) setE({ ...e, kind: 'as_day', weekday: Number(v.slice(7)) });
              else setE({ ...e, kind: v as DayException['kind'] });
            }}
            allowDeselect={false}
          />
          <Group justify="flex-end">
            <Button onClick={save}>Save</Button>
          </Group>
        </Stack>
      )}
    </Modal>
  );
}
