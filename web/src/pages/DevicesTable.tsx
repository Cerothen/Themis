import { Badge, Button, Group, Indicator, Text, Tooltip, UnstyledButton } from '@mantine/core';
import { IconListDetails, IconMessage } from '@tabler/icons-react';
import { useState } from 'react';
import type { Schemas } from '../api/client';
import { useAppRelease, useCapabilities, useDevices } from '../api/hooks';
import { MessageTablets } from '../components/MessageTablets';
import { KtTable, KtTierBadge, minAndroid } from '../kit';
import { DeviceEndModal, type EndKind } from './DeviceEndModal';
import { CONNECTION_HELP, DevicePanel } from './DevicePanel';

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

  const [ending, setEnding] = useState<{ device: Device; kind: EndKind } | null>(null);
  const [messaging, setMessaging] = useState(false);

  return (
    <>
      {(data?.items?.length ?? 0) > 0 && (
        <Group justify="flex-end" mb="xs">
          <Button size="xs" variant="light" leftSection={<IconMessage size={16} />} onClick={() => setMessaging(true)}>
            Message tablets…
          </Button>
        </Group>
      )}
      <MessageTablets opened={messaging} onClose={() => setMessaging(false)} />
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
                <UnstyledButton onClick={() => setOpen(d.id)}>
                  <Text size="sm" fw={500}>
                    {d.name}
                  </Text>
                  <Text size="xs" c="dimmed">
                    {[d.manufacturer, d.model].filter(Boolean).join(' ')} {d.sdk ? `· ${minAndroid(d.sdk)}` : ''}
                  </Text>
                </UnstyledButton>
              </Group>
            ),
          },
          { key: 'tier', header: 'Control', render: (d) => <KtTierBadge tier={d.controlTier} label={tierName(d.controlTier)} /> },
          { key: 'battery', header: 'Battery', render: (d) => (d.battery != null ? `${d.battery}%` : '—') },
          { key: 'phone', header: 'Phone number', render: (d) => d.phoneNumber || '—' },
          {
            key: 'seen',
            header: 'Last seen',
            render: (d) =>
              d.silentSince && !d.online ? (
                <Tooltip label="Not heard from for a while. It may be off, out of battery, offline, or the app was stopped.">
                  <Badge color="red" variant="light">
                    Quiet, {ago(d.lastSeenAt)}
                  </Badge>
                </Tooltip>
              ) : d.connection === 'asleep' ? (
                <Tooltip label={CONNECTION_HELP.asleep} multiline w={260}>
                  <Badge color="yellow" variant="light">
                    Asleep, {ago(d.lastSeenAt)}
                  </Badge>
                </Tooltip>
              ) : (
                <Text size="sm">{d.online ? 'now' : ago(d.lastSeenAt)}</Text>
              ),
          },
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
            width: 110,
            render: (d) => (
              <Group justify="flex-end">
                <Button size="xs" variant="light" leftSection={<IconListDetails size={16} />} onClick={() => setOpen(d.id)}>
                  Open
                </Button>
              </Group>
            ),
          },
        ]}
      />
      <DevicePanel deviceId={open} onClose={() => setOpen(null)} onEnd={(device, kind) => setEnding({ device, kind })} />
      <DeviceEndModal device={ending?.device ?? null} kind={ending?.kind ?? 'offboard'} onClose={() => setEnding(null)} />
    </>
  );
}
