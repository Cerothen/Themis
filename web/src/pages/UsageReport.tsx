import { ChildBadge } from '../components/ChildBadge';
import { Group, Progress, SegmentedControl, Select, Stack, Table, Text } from '@mantine/core';
import { AppIcon } from '../components/AppIcon';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap } from '../api/client';
import { useChildren } from '../api/hooks';
import { CsvButton } from '../components/CsvButton';

const hm = (s: number) => {
  const h = Math.floor(s / 3600);
  const m = Math.round((s % 3600) / 60);
  return h ? `${h} h ${m} min` : `${m} min`;
};

/** Screen time per child and day, and the most used apps. */
export function UsageReport() {
  const children = useChildren().data?.items ?? [];
  const [days, setDays] = useState('7');
  const [child, setChild] = useState<string>('');
  const { data } = useQuery({
    queryKey: ['usage', days, child],
    queryFn: () =>
      unwrap(
        api.GET('/api/v1/reports/usage', {
          params: { query: { days: Number(days), child: child || undefined } },
        }),
      ),
  });
  const rows = data?.days ?? [];
  const apps = data?.apps ?? [];
  const named = <T extends { childId?: string }>(list: T[]) =>
    list.map((r) => ({ child: children.find((c) => c.id === r.childId)?.name ?? '', ...r }));
  const maxDay = Math.max(1, ...rows.map((r) => r.seconds));
  const maxApp = Math.max(1, ...apps.map((a) => a.seconds));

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
        <CsvButton name="screen-time-days" rows={named(rows)} label="Days CSV" />
        <CsvButton name="screen-time-apps" rows={apps} label="Apps CSV" />
      </Group>
      {rows.length === 0 ? (
        <Text size="sm" c="dimmed">
          No screen time reported in this period. Tablets send it at each check-in.
        </Text>
      ) : (
        <>
          <Text fw={500}>Per day</Text>
          <Table verticalSpacing={4}>
            <Table.Tbody>
              {rows
                .slice()
                .reverse()
                .map((r) => (
                  <Table.Tr key={r.childId + r.day}>
                    <Table.Td w={120}>
                      <Text size="sm">
                        {new Date(r.day + 'T12:00:00').toLocaleDateString(undefined, { weekday: 'short', month: 'short', day: 'numeric' })}
                      </Text>
                    </Table.Td>
                    <Table.Td w={140}>
                      <ChildBadge childId={r.childId} />
                    </Table.Td>
                    <Table.Td>
                      <Progress value={(r.seconds / maxDay) * 100} aria-label="Share of the busiest day" />
                    </Table.Td>
                    <Table.Td w={110} ta="right">
                      <Text size="sm">{hm(r.seconds)}</Text>
                    </Table.Td>
                  </Table.Tr>
                ))}
            </Table.Tbody>
          </Table>
          <Text fw={500} mt="md">
            Most used apps
          </Text>
          <Table verticalSpacing={4}>
            <Table.Tbody>
              {apps.map((a) => (
                <Table.Tr key={a.package}>
                  <Table.Td w={40}>
                    <AppIcon pkg={a.package} label={a.label} />
                  </Table.Td>
                  <Table.Td w={260}>
                    <Text size="sm">{a.label}</Text>
                    {a.label !== a.package && (
                      <Text size="xs" c="dimmed" ff="monospace">
                        {a.package}
                      </Text>
                    )}
                  </Table.Td>
                  <Table.Td>
                    <Progress value={(a.seconds / maxApp) * 100} color="grape" aria-label="Share of the most used app" />
                  </Table.Td>
                  <Table.Td w={110} ta="right">
                    <Text size="sm">{hm(a.seconds)}</Text>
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
