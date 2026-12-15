import { Badge, Group, Modal, ScrollArea, Switch, Table, Text, TextInput } from '@mantine/core';
import { AppIcon } from '../components/AppIcon';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap } from '../api/client';

/** The apps a tablet reported at its last check-in. */
export function DeviceAppsModal({ deviceId, onClose }: { deviceId: string | null; onClose: () => void }) {
  const [q, setQ] = useState('');
  const [all, setAll] = useState(false);
  const { data } = useQuery({
    queryKey: ['device-apps', deviceId],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/apps', { params: { path: { id: deviceId! } } })),
    enabled: !!deviceId,
  });
  const items = (data?.items ?? []).filter(
    (a) => (all || a.launchable) && (a.label + a.package).toLowerCase().includes(q.toLowerCase()),
  );
  return (
    <Modal opened={deviceId != null} onClose={onClose} title="Installed apps" size="lg">
      <Group mb="sm">
        <TextInput placeholder="Search" value={q} onChange={(e) => setQ(e.currentTarget.value)} style={{ flex: 1 }} />
        <Switch label="Include background apps" checked={all} onChange={(e) => setAll(e.currentTarget.checked)} />
      </Group>
      {data && data.items?.length === 0 && (
        <Text size="sm" c="dimmed">
          This tablet hasn't reported its apps yet. It does at its next check-in.
        </Text>
      )}
      <ScrollArea.Autosize mah={480}>
        <Table verticalSpacing={4}>
          <Table.Tbody>
            {items.map((a) => (
              <Table.Tr key={a.package}>
                <Table.Td w={40}>
                  <AppIcon pkg={a.package} label={a.label} />
                </Table.Td>
                <Table.Td>
                  <Text size="sm">{a.label || a.package}</Text>
                  <Text size="xs" c="dimmed" ff="monospace">
                    {a.package}
                  </Text>
                </Table.Td>
                <Table.Td>{a.system && <Badge variant="light" color="gray">System</Badge>}</Table.Td>
                <Table.Td>
                  <Text size="xs" c="dimmed">
                    {a.version}
                  </Text>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </ScrollArea.Autosize>
    </Modal>
  );
}
