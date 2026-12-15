import { ChildBadge } from '../components/ChildBadge';
import { Badge, Group, Indicator, Stack, Table, Text } from '@mantine/core';
import type { components } from '../api/schema';
import { useEffect, useState } from 'react';
import { useChildren, useDevices, useMe } from '../api/hooks';
import { AdjustTime } from '../components/AdjustTime';
import { AppIcon } from '../components/AppIcon';

type Now = components['schemas']['DeviceNow'];

export const STATE: Record<string, { label: string; color: string }> = {
  screen_off: { label: 'Screen off', color: 'gray' },
  choose_child: {
    label: 'Waiting for someone to pick their name',
    color: 'gray',
  },
  no_rules: { label: 'No rules yet', color: 'gray' },
  paused: { label: 'Rules paused', color: 'yellow' },
  locked: { label: 'Locked', color: 'red' },
  limited: { label: 'Time limited', color: 'blue' },
  unlimited: { label: 'No limit now', color: 'green' },
};

const ago = (iso: string, now: number) => {
  const m = Math.round((now - Date.parse(iso)) / 60_000);
  if (m < 1) return 'just now';
  if (m < 60) return `${m} min ago`;
  const h = Math.round(m / 60);
  return h < 48 ? `${h} h ago` : new Date(iso).toLocaleDateString();
};

/** Time left as of now: counts down from the tablet's last report while the screen is on. */
const left = (n: Now, now: number) => {
  if (n.remainingSeconds == null) return null;
  const s = n.state === 'limited' ? n.remainingSeconds - (now - Date.parse(n.reportedAt)) / 1000 : n.remainingSeconds;
  return Math.max(0, Math.round(s / 60));
};

export const describe = (n: Now | undefined, now: number) => {
  if (!n) return 'No report yet';
  const mins = left(n, now);
  if (n.state === 'limited' && mins != null) return `${mins} min left`;
  return STATE[n.state]?.label ?? n.state;
};

/** Live view: each child's time left and each tablet's state, updated as tablets report. */
export function RightNow() {
  const devices = useDevices().data?.items ?? [];
  const children = useChildren().data?.items ?? [];
  const role = useMe().data?.role;
  const canAdjust = role === 'admin' || role === 'approver';
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 30_000);
    return () => clearInterval(t);
  }, []);

  // Each child's newest report from any tablet.
  const latest = new Map<string, { n: Now; device: string }>();
  for (const d of devices) {
    const n = d.now;
    if (!n?.childId) continue;
    const cur = latest.get(n.childId);
    if (!cur || cur.n.reportedAt < n.reportedAt) latest.set(n.childId, { n, device: d.name });
  }

  if (devices.length === 0) {
    return (
      <Text size="sm" c="dimmed">
        No tablets yet. Set one up under Devices.
      </Text>
    );
  }
  return (
    <Stack gap="md">
      {children.length > 0 && (
        <Table verticalSpacing={6}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Child</Table.Th>
              <Table.Th>Right now</Table.Th>
              <Table.Th>Where</Table.Th>
              {canAdjust && <Table.Th />}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {children.map((c) => {
              const l = latest.get(c.id);
              const active = l && l.n.state !== 'screen_off' && now - Date.parse(l.n.reportedAt) < 15 * 60_000;
              const mins = l ? left(l.n, now) : null;
              return (
                <Table.Tr key={c.id}>
                  <Table.Td>
                    <ChildBadge childId={c.id} size="md" />
                  </Table.Td>
                  <Table.Td>
                    {l ? (
                      <Group gap={6}>
                        <Badge variant="light" color={STATE[l.n.state]?.color ?? 'gray'}>
                          {describe(l.n, now)}
                        </Badge>
                        {l.n.state === 'screen_off' && mins != null && (
                          <Text size="xs" c="dimmed">
                            {mins} min left
                          </Text>
                        )}
                      </Group>
                    ) : (
                      <Text size="sm" c="dimmed">
                        Not seen on a tablet yet
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>
                    {l && (
                      <Text size="xs" c="dimmed">
                        {active ? `Using ${l.device}` : `${l.device}, ${ago(l.n.reportedAt, now)}`}
                      </Text>
                    )}
                  </Table.Td>
                  {canAdjust && (
                    <Table.Td ta="right">
                      <AdjustTime childId={c.id} childName={c.name} />
                    </Table.Td>
                  )}
                </Table.Tr>
              );
            })}
          </Table.Tbody>
        </Table>
      )}
      <Table verticalSpacing={6}>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Tablet</Table.Th>
            <Table.Th>Who</Table.Th>
            <Table.Th>In front</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {devices.map((d) => (
            <Table.Tr key={d.id}>
              <Table.Td>
                <Group gap="xs" wrap="nowrap">
                  <Indicator
                    color={d.online ? 'green' : d.connection === 'asleep' ? 'yellow' : 'gray'}
                    size={9}
                    position="middle-start"
                    offset={-10}
                    processing={d.online}
                  >
                    <Text size="sm" ml={6}>
                      {d.name}
                    </Text>
                  </Indicator>
                </Group>
                <Text size="xs" c="dimmed" ml={6}>
                  {d.online
                    ? 'Online'
                    : d.lastSeenAt
                      ? `${d.connection === 'asleep' ? 'Asleep, last' : 'Last'} seen ${ago(d.lastSeenAt, now)}`
                      : 'Never seen'}
                  {d.battery != null && ` · ${d.battery}% battery`}
                </Text>
              </Table.Td>
              <Table.Td>
                {d.now?.childId ? <ChildBadge childId={d.now.childId} /> : <Text size="sm">—</Text>}
                <Text size="xs" c="dimmed">
                  {describe(d.now ?? undefined, now)}
                </Text>
              </Table.Td>
              <Table.Td>
                {d.now?.package && d.now.state !== 'screen_off' ? (
                  <Group gap={6} wrap="nowrap">
                    <AppIcon pkg={d.now.package} label={d.now.appLabel} size={22} />
                    <Text size="sm">{d.now.appLabel || d.now.package}</Text>
                  </Group>
                ) : (
                  <Text size="sm" c="dimmed">
                    —
                  </Text>
                )}
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Stack>
  );
}
