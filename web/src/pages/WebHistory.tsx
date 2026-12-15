import { ChildBadge } from '../components/ChildBadge';
import { Anchor, Badge, Group, SegmentedControl, Select, Stack, Table, Text } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap } from '../api/client';
import { useChildren } from '../api/hooks';
import { CsvButton } from '../components/CsvButton';

const BROWSERS: Record<string, string> = {
  'com.android.chrome': 'Chrome',
  'com.chrome.beta': 'Chrome Beta',
  'com.microsoft.emmx': 'Edge',
  'com.brave.browser': 'Brave',
  'org.mozilla.firefox': 'Firefox',
  'com.sec.android.app.sbrowser': 'Samsung Internet',
};

const when = (iso: string) =>
  new Date(iso).toLocaleString(undefined, {
    weekday: 'short',
    month: 'short',
    day: 'numeric',
    hour: 'numeric',
    minute: '2-digit',
  });

/** Pages children opened in a browser on their tablets, and the most visited sites. */
export function WebHistory() {
  const children = useChildren().data?.items ?? [];
  const [days, setDays] = useState('7');
  const [child, setChild] = useState('');
  const [host, setHost] = useState('');
  const { data } = useQuery({
    queryKey: ['web-history', days, child, host],
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/reports/web', {
          params: {
            query: {
              days: Number(days),
              child: child || undefined,
              host: host || undefined,
            },
          },
        }),
      ),
  });
  const visits = data?.visits ?? [];
  const hosts = data?.hosts ?? [];
  const named = <T extends { childId?: string }>(list: T[]) =>
    list.map((r) => ({ child: children.find((c) => c.id === r.childId)?.name ?? '', ...r }));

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
          data={[{ value: '', label: 'Every child' }, ...children.map((c) => ({ value: c.id, label: c.name }))]}
          value={child}
          onChange={(v) => setChild(v ?? '')}
          allowDeselect={false}
          w={200}
        />
        {host && (
          <Badge
            variant="light"
            rightSection={
              <Anchor size="xs" onClick={() => setHost('')}>
                ✕
              </Anchor>
            }
          >
            {host}
          </Badge>
        )}
        <CsvButton name="web-history" rows={named(visits)} label="Pages CSV" />
        <CsvButton name="web-sites" rows={hosts} label="Sites CSV" />
      </Group>
      <Text size="xs" c="dimmed">
        Read from the address bar of Chrome, Edge, Brave, Firefox and Samsung Internet on tablets with accessibility on. Some browsers show only the
        site, not the whole address. Kept 30 days.
      </Text>
      {visits.length === 0 ? (
        <Text size="sm" c="dimmed">
          No web pages reported in this period. Tablets send them at each check-in.
        </Text>
      ) : (
        <>
          {!host && (
            <>
              <Text fw={500}>Most visited sites</Text>
              <Table verticalSpacing={4}>
                <Table.Tbody>
                  {hosts.map((h) => (
                    <Table.Tr key={h.host}>
                      <Table.Td>
                        <Anchor size="sm" onClick={() => setHost(h.host)}>
                          {h.host}
                        </Anchor>
                      </Table.Td>
                      <Table.Td w={90} ta="right">
                        <Text size="sm">{h.visits === 1 ? '1 visit' : `${h.visits} visits`}</Text>
                      </Table.Td>
                      <Table.Td w={190} ta="right">
                        <Text size="xs" c="dimmed">
                          last {when(h.last)}
                        </Text>
                      </Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </>
          )}
          <Text fw={500} mt="md">
            {host ? `Pages on ${host}` : 'Latest pages'}
          </Text>
          <Table verticalSpacing={4} striped>
            <Table.Tbody>
              {visits.map((v) => (
                <Table.Tr key={v.id}>
                  <Table.Td w={170}>
                    <Text size="xs">{when(v.visitedAt)}</Text>
                  </Table.Td>
                  {!child && (
                    <Table.Td w={120}>
                      <ChildBadge childId={v.childId} />
                    </Table.Td>
                  )}
                  <Table.Td style={{ wordBreak: 'break-all' }}>
                    <Text size="sm">{v.url}</Text>
                  </Table.Td>
                  <Table.Td w={130}>
                    <Text size="xs" c="dimmed">
                      {BROWSERS[v.browser] ?? v.browser}
                    </Text>
                  </Table.Td>
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </>
      )}
    </Stack>
  );
}
