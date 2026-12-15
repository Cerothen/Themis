import { Badge, Button, Group, Stack, Table, Text, TextInput } from '@mantine/core';
import { useDebouncedValue } from '@mantine/hooks';
import { useInfiniteQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { CsvButton } from '../components/CsvButton';

type Entry = Schemas['AuditEntry'];
const PAGE = 100;

// Plain words for actions; anything else is shown from its id ("update-child" -> "Update child").
const ACTIONS: Record<string, string> = {
  'child.adjust_time': 'Added or took away minutes',
  'child.adjust_bank': 'Changed the time bank',
  'child.time_overused': 'Warning: went past a time limit while devices were offline',
  'device.pin.view': 'Viewed the override PIN',
  'device.pin.rotate': 'Changed the override PIN',
  'device.tier_dropped': 'Control level dropped',
  'device.silent': 'Went quiet',
  'device.back': 'Checked in again',
  'chore.approved': 'Checked a chore',
  'chore.denied': 'Said a chore was not done',
  'system.backup': 'Downloaded a backup',
  'device.network.set': 'Changed DNS filter or VPN',
  'screenshot.view': 'Viewed a screenshot',
  'time_request.approved': 'Approved more time',
  'time_request.denied': 'Said no to more time',
  'guardian.children': 'Changed linked children',
  'domains.set': 'Changed blocked websites',
  'domains.hidden.set': 'Changed hidden domains in the domain report',
  'day_exception.save': 'Saved a holiday',
  'day_exception.delete': 'Deleted a holiday',
  'apk.upload': 'Uploaded an app',
  'apk.delete': 'Deleted an app',
  'release.upload': 'Uploaded a tablet app release',
};

function overBy(d: unknown): string {
  const s = Number((d as { seconds?: number } | undefined)?.seconds ?? 0);
  return s > 0 ? ` (by ${Math.ceil(s / 60)} min; the balance stays at 0)` : '';
}

export function describeAction(a: string): string {
  if (ACTIONS[a]) return ACTIONS[a];
  if (a.startsWith('device.command.')) return 'Sent ' + a.slice('device.command.'.length).replace(/_/g, ' ');
  const s = a.replace(/[-._]/g, ' ').trim();
  return s.charAt(0).toUpperCase() + s.slice(1);
}

/** Settings › Activity log: what guardians changed and what tablets reported, newest first. */
export function ActivityLog() {
  const [q, setQ] = useState('');
  const [search] = useDebouncedValue(q, 300);
  const log = useInfiniteQuery({
    queryKey: ['audit', search],
    initialPageParam: '',
    queryFn: ({ pageParam }) =>
      unwrap(api.GET('/api/v1/audit', { params: { query: { limit: PAGE, q: search || undefined, before: pageParam || undefined } } })),
    getNextPageParam: (last) => {
      const l = (last.items ?? []).filter((e): e is Entry => !!e);
      return l.length < PAGE ? undefined : l[l.length - 1].at;
    },
  });
  const items: Entry[] = (log.data?.pages.flatMap((p) => p.items ?? []) ?? []).filter((e): e is Entry => !!e);
  return (
    <Stack gap="sm">
      <Group>
        <TextInput placeholder="Search by action, person or tablet" value={q} onChange={(e) => setQ(e.currentTarget.value)} w={360} />
        <CsvButton name="activity-log" rows={items.map(({ details: _d, ...e }) => ({ ...e, what: describeAction(e.action) }))} />
      </Group>
      {items.length === 0 && !log.isLoading ? (
        <Text size="sm" c="dimmed">
          Nothing logged{search ? ' that matches' : ' yet'}.
        </Text>
      ) : (
        <Table verticalSpacing={6} striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>When</Table.Th>
              <Table.Th>Who</Table.Th>
              <Table.Th>What</Table.Th>
              <Table.Th>About</Table.Th>
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {items.map((e) => (
              <Table.Tr key={e.id}>
                <Table.Td>
                  <Text size="sm">{new Date(e.at).toLocaleString()}</Text>
                </Table.Td>
                <Table.Td>
                  <Group gap={6} wrap="nowrap">
                    <Text size="sm">{e.actorName || 'Removed'}</Text>
                    {e.actorKind === 'device' && (
                      <Badge size="xs" variant="light">
                        tablet
                      </Badge>
                    )}
                  </Group>
                </Table.Td>
                <Table.Td>
                  <Text size="sm" title={e.action} c={e.action === 'child.time_overused' ? 'orange' : undefined}>
                    {describeAction(e.action)}
                    {e.action === 'child.time_overused' && overBy(e.details)}
                  </Text>
                </Table.Td>
                <Table.Td>
                  <Text size="sm" c={e.targetName ? undefined : 'dimmed'} ff={e.targetName ? undefined : 'monospace'}>
                    {e.targetName || e.target || ''}
                  </Text>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
      {log.hasNextPage && (
        <Button variant="subtle" size="xs" onClick={() => log.fetchNextPage()} loading={log.isFetchingNextPage} w="fit-content">
          Older entries
        </Button>
      )}
    </Stack>
  );
}
