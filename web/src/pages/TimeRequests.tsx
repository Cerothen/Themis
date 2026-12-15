import { ChildBadge } from '../components/ChildBadge';
import { Badge, Button, Group, Select, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useMe } from '../api/hooks';

type Req = Schemas['TimeRequest'];
const ago = (iso: string) => {
  const m = Math.round((Date.now() - new Date(iso).getTime()) / 60000);
  return m < 1 ? 'just now' : `${m} min ago`;
};

function RequestRow({ r, canDecide }: { r: Req; canDecide: boolean }) {
  const qc = useQueryClient();
  const [minutes, setMinutes] = useState(String(r.minutes));
  const [busy, setBusy] = useState(false);
  async function decide(approve: boolean) {
    setBusy(true);
    try {
      await unwrap(
        api.POST('/api/v1/time-requests/{id}/decision', {
          params: { path: { id: r.id } },
          body: { approve, minutes: Number(minutes) },
        }),
      );
      notifications.show({
        color: 'green',
        message: approve ? `${r.childName} gets ${minutes} more minutes.` : `Told ${r.childName} no.`,
      });
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    } finally {
      setBusy(false);
      qc.invalidateQueries({ queryKey: ['time-requests'] });
    }
  }
  return (
    <Stack gap={6}>
      <Group justify="space-between" wrap="nowrap">
        <div>
          <Text size="sm" fw={500}>
            <ChildBadge childId={r.childId} fallback={r.childName} /> asks for {r.minutes} min
          </Text>
          <Text size="xs" c="dimmed">
            {r.deviceName} · {ago(r.createdAt)}
            {r.reason ? ` · “${r.reason}”` : ''}
          </Text>
        </div>
        {r.status !== 'pending' && (
          <Badge color={r.status === 'approved' ? 'green' : 'gray'} variant="light">
            {r.status === 'approved' ? `+${r.grantedMinutes} min` : 'Denied'}
          </Badge>
        )}
      </Group>
      {r.status === 'pending' && canDecide && (
        <Group gap="xs">
          <Select
            size="xs"
            w={100}
            value={minutes}
            onChange={(v) => setMinutes(v ?? String(r.minutes))}
            data={[...new Set([r.minutes, 5, 15, 30, 60])].sort((a, b) => a - b).map((m) => ({ value: String(m), label: `${m} min` }))}
            allowDeselect={false}
            aria-label="Minutes to give"
          />
          <Button size="xs" loading={busy} onClick={() => decide(true)}>
            Approve
          </Button>
          <Button size="xs" variant="default" loading={busy} onClick={() => decide(false)}>
            Deny
          </Button>
        </Group>
      )}
    </Stack>
  );
}

/** Pending "Ask for more time" requests, with approve and deny. Updates live. */
export function TimeRequests() {
  const me = useMe();
  const canDecide = me.data?.role === 'admin' || me.data?.role === 'approver';
  const { data } = useQuery({
    queryKey: ['time-requests'],
    queryFn: () => unwrap(api.GET('/api/v1/time-requests', { params: { query: { all: true } } })),
    refetchInterval: 60_000,
  });
  const items = (data?.items ?? []).filter((r) => r.status !== 'pending' || Date.now() - new Date(r.createdAt).getTime() < 30 * 60_000).slice(0, 8);
  if (items.length === 0)
    return (
      <Text size="sm" c="dimmed">
        No requests right now. Children can ask from the tablet when their time is up.
      </Text>
    );
  return (
    <Stack gap="md">
      {items.map((r) => (
        <RequestRow key={r.id} r={r} canDecide={canDecide} />
      ))}
    </Stack>
  );
}
