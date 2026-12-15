import { ActionIcon, Group, Indicator, Menu, Text, Tooltip } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconDots, IconListDetails } from '@tabler/icons-react';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useCapabilities, useDevices } from '../api/hooks';
import { KtTable, KtTierBadge, minAndroid } from '../kit';
import { DeviceCapabilitiesModal } from './DeviceCapabilitiesModal';

type Device = Schemas['Device'];

function ago(iso?: string) {
  if (!iso) return 'never';
  const s = Math.round((Date.now() - Date.parse(iso)) / 1000);
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.round(s / 60)} min ago`;
  if (s < 86400) return `${Math.round(s / 3600)} h ago`;
  return `${Math.round(s / 86400)} d ago`;
}

export function DevicesTable() {
  const { data } = useDevices();
  const caps = useCapabilities();
  const [open, setOpen] = useState<string | null>(null);
  const tierName = (id: string) => caps.data?.tiers?.find((t) => t.id === id)?.name ?? id;

  async function send(d: Device, kind: string) {
    try {
      const cmd = await unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: d.id } }, body: { kind } }));
      notifications.show({ message: `${kind} ${cmd.status === 'delivered' ? 'sent' : 'queued until the device connects'}`, color: 'green' });
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }

  return (
    <>
      <KtTable<Device>
        rows={data?.items ?? []}
        rowKey={(d) => d.id}
        empty="No devices yet. Use Add a device to enroll one."
        columns={[
          {
            key: 'name',
            header: 'Device',
            render: (d) => (
              <Group gap="sm" wrap="nowrap">
                <Tooltip label={d.online ? 'Connected now' : 'Not connected'}>
                  <Indicator color={d.online ? 'green' : 'gray'} size={9} position="middle-start" offset={-2} children={<span />} />
                </Tooltip>
                <div>
                  <Text size="sm" fw={500}>
                    {d.name}
                  </Text>
                  <Text size="xs" c="dimmed">
                    {[d.manufacturer, d.model].filter(Boolean).join(' ')} {d.sdk ? `· ${minAndroid(d.sdk)}` : ''}
                  </Text>
                </div>
              </Group>
            ),
          },
          { key: 'tier', header: 'Control', render: (d) => <KtTierBadge tier={d.controlTier} label={tierName(d.controlTier)} /> },
          { key: 'battery', header: 'Battery', render: (d) => (d.battery != null ? `${d.battery}%` : '—') },
          { key: 'seen', header: 'Last seen', render: (d) => <Text size="sm">{d.online ? 'now' : ago(d.lastSeenAt)}</Text> },
          { key: 'version', header: 'App', render: (d) => <Text size="sm" ff="monospace">{d.appVersion || '—'}</Text> },
          {
            key: 'actions',
            header: '',
            width: 90,
            render: (d) => (
              <Group gap={4} justify="flex-end" wrap="nowrap">
                <Tooltip label="Capabilities">
                  <ActionIcon variant="subtle" onClick={() => setOpen(d.id)} aria-label="Capabilities">
                    <IconListDetails size={18} />
                  </ActionIcon>
                </Tooltip>
                <Menu position="bottom-end">
                  <Menu.Target>
                    <ActionIcon variant="subtle" aria-label="Actions">
                      <IconDots size={18} />
                    </ActionIcon>
                  </Menu.Target>
                  <Menu.Dropdown>
                    <Menu.Item onClick={() => send(d, 'lock')}>Lock now</Menu.Item>
                    <Menu.Item onClick={() => send(d, 'sync')}>Sync now</Menu.Item>
                  </Menu.Dropdown>
                </Menu>
              </Group>
            ),
          },
        ]}
      />
      <DeviceCapabilitiesModal deviceId={open} onClose={() => setOpen(null)} />
    </>
  );
}
