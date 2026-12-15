import { Badge, Button, Group, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useMe } from '../api/hooks';
import { ChildBadge } from '../components/ChildBadge';

type Check = Schemas['ChoreCheck'];

function CheckRow({ c, canDecide }: { c: Check; canDecide: boolean }) {
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  async function decide(approve: boolean) {
    setBusy(true);
    try {
      await unwrap(api.POST('/api/v1/chore-checks/{id}/decision', { params: { path: { id: c.id } }, body: { approve } }));
      notifications.show({ color: 'green', message: approve ? `${c.childName} gets ${c.minutes} min.` : `Told ${c.childName} not this time.` });
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    } finally {
      setBusy(false);
      qc.invalidateQueries({ queryKey: ['chore-checks'] });
    }
  }
  return (
    <Group justify="space-between" wrap="nowrap">
      <div>
        <Text size="sm" fw={500}>
          <ChildBadge childId={c.childId} fallback={c.childName} /> {c.choreName}
        </Text>
        <Text size="xs" c="dimmed">
          +{c.minutes} min · {c.deviceName || 'tablet removed'} ·{' '}
          {new Date(c.createdAt).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}
        </Text>
      </div>
      {c.status === 'pending' ? (
        canDecide && (
          <Group gap={6} wrap="nowrap">
            <Button size="compact-xs" color="green" loading={busy} onClick={() => decide(true)}>
              Done
            </Button>
            <Button size="compact-xs" variant="light" color="red" loading={busy} onClick={() => decide(false)}>
              Not done
            </Button>
          </Group>
        )
      ) : (
        <Badge variant="light" color={c.status === 'approved' ? 'green' : 'gray'}>
          {c.status === 'approved' ? 'Checked' : 'Not done'}
        </Badge>
      )}
    </Group>
  );
}

/** Chores children ticked off: pending ones first, then today's answered ones. Updates live. */
export function ChoreChecks() {
  const role = useMe().data?.role;
  const canDecide = role === 'admin' || role === 'approver';
  const { data } = useQuery({
    queryKey: ['chore-checks'],
    queryFn: () => unwrap(api.GET('/api/v1/chore-checks', { params: { query: { all: true } } })),
    refetchInterval: 60_000,
  });
  const today = new Date().toLocaleDateString('en-CA');
  const items = (data?.items ?? [])
    .filter((c) => c.status === 'pending' || c.day === today)
    .sort((a, b) => Number(b.status === 'pending') - Number(a.status === 'pending'))
    .slice(0, 10);
  if (items.length === 0)
    return (
      <Text size="sm" c="dimmed">
        Nothing to check. Add chores under Children; they tick them off on the tablet.
      </Text>
    );
  return (
    <Stack gap="sm">
      {items.map((c) => (
        <CheckRow key={c.id} c={c} canDecide={canDecide} />
      ))}
    </Stack>
  );
}
