import { ActionIcon, Button, Chip, Group, NumberInput, Stack, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconTrash } from '@tabler/icons-react';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useMe } from '../../api/hooks';
import { fail } from './shared';

type Chore = Schemas['Chore'];
const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

/** A child's chores: ticked off on the tablet, checked by a parent, worth bonus minutes. */
export function ChoresEditor({ childId, childName }: { childId: string; childName: string }) {
  const admin = useMe().data?.role === 'admin';
  const [items, setItems] = useState<Chore[] | null>(null);
  useEffect(() => {
    setItems(null);
    unwrap(api.GET('/api/v1/children/{id}/chores', { params: { path: { id: childId } } }))
      .then((r) => setItems(r.items ?? []))
      .catch(fail);
  }, [childId]);
  if (!items) return null;
  const set = (i: number, c: Chore) => setItems(items.map((x, j) => (j === i ? c : x)));

  async function save() {
    try {
      const r = await unwrap(api.PUT('/api/v1/children/{id}/chores', { params: { path: { id: childId } }, body: { items: items! } }));
      setItems(r.items ?? []);
      notifications.show({ color: 'green', message: 'Saved. Tablets pick it up at their next sync.' });
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Stack gap="sm">
      <Text size="sm" c="dimmed">
        {childName} ticks a chore off on the tablet; once a parent checks it on the dashboard, the minutes are added to the current window (or unlock
        apps for that long). Each chore can be ticked once a day.
      </Text>
      {items.map((c, i) => (
        <Group key={c.id || i} gap="xs" wrap="nowrap" align="center">
          <TextInput
            value={c.name}
            onChange={(e) => set(i, { ...c, name: e.currentTarget.value })}
            placeholder="Unload the dishwasher"
            maxLength={80}
            disabled={!admin}
            w={240}
          />
          <NumberInput
            value={c.minutes}
            onChange={(v) => set(i, { ...c, minutes: Number(v) || 0 })}
            min={0.25}
            max={240}
            step={0.25}
            decimalScale={2}
            suffix=" min"
            disabled={!admin}
            w={110}
          />
          <Chip.Group multiple value={(c.days ?? []).map(String)} onChange={(v) => set(i, { ...c, days: v.map(Number).sort() })}>
            <Group gap={4} wrap="nowrap">
              {DAYS.map((d, k) => (
                <Chip key={d} value={String(k + 1)} size="xs" disabled={!admin}>
                  {d}
                </Chip>
              ))}
            </Group>
          </Chip.Group>
          {admin && (
            <ActionIcon variant="subtle" color="red" aria-label="Remove" onClick={() => setItems(items.filter((_, j) => j !== i))}>
              <IconTrash size={16} />
            </ActionIcon>
          )}
        </Group>
      ))}
      <Text size="xs" c="dimmed">
        No days picked means every day.
      </Text>
      {admin && (
        <Group justify="space-between">
          <Button variant="default" size="xs" onClick={() => setItems([...items, { name: '', minutes: 10, days: [] }])}>
            Add a chore
          </Button>
          <Button onClick={save} disabled={items.some((c) => !c.name.trim() || c.minutes < 0.25 || (c.minutes * 4) % 1 !== 0)}>
            Save
          </Button>
        </Group>
      )}
    </Stack>
  );
}
