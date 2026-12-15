import { ActionIcon, Badge, Group, Indicator, Menu, Text, Tooltip } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconDots, IconListDetails } from '@tabler/icons-react';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useAppRelease, useCapabilities, useDevices } from '../api/hooks';
import { KtTable, KtTierBadge, minAndroid } from '../kit';
import { DeviceCapabilitiesModal } from './DeviceCapabilitiesModal';
import { DevicePinModal } from './DevicePinModal';
import { DeviceAppsModal } from './DeviceAppsModal';
import { DeviceEndModal, type EndKind } from './DeviceEndModal';
import { DeviceLiveModal } from './DeviceLiveModal';
import { DeviceScreenshotsModal } from './DeviceScreenshotsModal';
import { DeviceAssignmentModal } from './rules/DeviceAssignmentModal';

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
  const latest = useAppRelease().data?.release?.versionName;
  const [open, setOpen] = useState<string | null>(null);
  const tierName = (id: string) => caps.data?.tiers?.find((t) => t.id === id)?.name ?? id;

  const [pinFor, setPinFor] = useState<string | null>(null);
  const [assignFor, setAssignFor] = useState<string | null>(null);
  const [appsFor, setAppsFor] = useState<string | null>(null);
  const [shotsFor, setShotsFor] = useState<string | null>(null);
  const [liveFor, setLiveFor] = useState<string | null>(null);
  const [ending, setEnding] = useState<{ device: Device; kind: EndKind } | null>(null);

  async function send(d: Device, kind: string, label: string, payload?: Record<string, unknown>) {
    try {
      const cmd = await unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: d.id } }, body: { kind, payload } }));
      notifications.show({ message: `${label}: ${cmd.status === 'delivered' ? 'sent' : 'queued until the device connects'}`, color: 'green' });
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
          {
            key: 'version',
            header: 'App',
            render: (d) => (
              <Group gap={6} wrap="nowrap">
                <Text size="sm" ff="monospace">
                  {d.appVersion || '—'}
                </Text>
                {latest && d.platform === 'android' && d.appVersion && d.appVersion !== latest && (
                  <Tooltip label={`${latest} is available`}>
                    <Badge size="xs" variant="light">
                      Update
                    </Badge>
                  </Tooltip>
                )}
              </Group>
            ),
          },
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
                    <Menu.Label>Rules</Menu.Label>
                    <Menu.Item onClick={() => send(d, 'pause_restrictions', 'Unlock for 15 minutes', { minutes: 15 })}>Unlock apps for 15 minutes</Menu.Item>
                    <Menu.Item onClick={() => send(d, 'pause_restrictions', 'Unlock for 1 hour', { minutes: 60 })}>Unlock apps for 1 hour</Menu.Item>
                    <Menu.Item onClick={() => send(d, 'resume_restrictions', 'Rules back on')}>Turn rules back on</Menu.Item>
                    <Menu.Label>Device</Menu.Label>
                    <Menu.Item onClick={() => send(d, 'lock', 'Lock screen')}>Lock screen now</Menu.Item>
                    <Menu.Item onClick={() => send(d, 'unlock_screen', 'Unlock screen')}>Unlock screen now</Menu.Item>
                    <Menu.Item onClick={() => send(d, 'sync', 'Sync')}>Sync now</Menu.Item>
                    <Menu.Item onClick={() => send(d, 'update_app', 'Update app')}>Update app now</Menu.Item>
                    <Menu.Item onClick={() => setAssignFor(d.id)}>Who uses this tablet</Menu.Item>
                    <Menu.Item onClick={() => setAppsFor(d.id)}>Installed apps</Menu.Item>
                    <Menu.Item onClick={() => setShotsFor(d.id)}>Screenshots</Menu.Item>
                    <Menu.Item onClick={() => setLiveFor(d.id)}>Watch screen live</Menu.Item>
                    <Menu.Item onClick={() => setPinFor(d.id)}>Show override PIN</Menu.Item>
                    <Menu.Divider />
                    <Menu.Item color="red" onClick={() => setEnding({ device: d, kind: 'offboard' })}>
                      Offboard (remove the app)…
                    </Menu.Item>
                    <Menu.Item color="red" onClick={() => setEnding({ device: d, kind: 'wipe' })}>
                      Erase tablet (factory reset)…
                    </Menu.Item>
                  </Menu.Dropdown>
                </Menu>
              </Group>
            ),
          },
        ]}
      />
      <DeviceCapabilitiesModal deviceId={open} onClose={() => setOpen(null)} />
      <DevicePinModal deviceId={pinFor} onClose={() => setPinFor(null)} />
      <DeviceAssignmentModal deviceId={assignFor} onClose={() => setAssignFor(null)} />
      <DeviceAppsModal deviceId={appsFor} onClose={() => setAppsFor(null)} />
      <DeviceScreenshotsModal deviceId={shotsFor} onClose={() => setShotsFor(null)} />
      <DeviceLiveModal deviceId={liveFor} onClose={() => setLiveFor(null)} />
      <DeviceEndModal device={ending?.device ?? null} kind={ending?.kind ?? 'offboard'} onClose={() => setEnding(null)} />
    </>
  );
}
