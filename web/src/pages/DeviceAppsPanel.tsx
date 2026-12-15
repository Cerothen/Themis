import { Badge, Button, Group, ScrollArea, Switch, Table, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMe } from '../api/hooks';
import { InstallApp } from './InstallApp';
import { AppIcon } from '../components/AppIcon';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap } from '../api/client';

/** The apps a tablet reported at its last check-in. */
export function DeviceAppsPanel({ deviceId }: { deviceId: string | null }) {
  const [q, setQ] = useState('');
  const [all, setAll] = useState(false);
  const admin = useMe().data?.role === 'admin';
  async function uninstall(pkg: string, label: string) {
    try {
      await unwrap(
        api.POST('/api/v1/devices/{id}/commands', {
          params: { path: { id: deviceId! } },
          body: { kind: 'uninstall_app', payload: { package: pkg } },
        }),
      );
      notifications.show({ color: 'green', message: `Removing ${label}. Tablets without Device Owner ask the child to confirm.` });
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    }
  }
  const { data } = useQuery({
    queryKey: ['device-apps', deviceId],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/apps', { params: { path: { id: deviceId! } } })),
    enabled: !!deviceId,
  });
  const items = (data?.items ?? []).filter((a) => (all || a.launchable) && (a.label + a.package).toLowerCase().includes(q.toLowerCase()));
  return (
    <>
      {admin && deviceId && (
        <div style={{ marginBottom: 16 }}>
          <InstallApp deviceId={deviceId} />
        </div>
      )}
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
                <Table.Td>
                  {a.system && (
                    <Badge variant="light" color="gray">
                      System
                    </Badge>
                  )}
                </Table.Td>
                <Table.Td>
                  <Text size="xs" c="dimmed">
                    {a.version}
                  </Text>
                </Table.Td>
                <Table.Td w={90}>
                  {admin && !a.system && (
                    <Button size="compact-xs" variant="subtle" color="red" onClick={() => uninstall(a.package, a.label || a.package)}>
                      Remove
                    </Button>
                  )}
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </ScrollArea.Autosize>
    </>
  );
}
