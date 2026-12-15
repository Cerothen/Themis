import { Alert, Badge, Button, Divider, Group, Modal, PasswordInput, SimpleGrid, Stack, Tabs, Text, Tooltip } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { notifications } from '@mantine/notifications';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useAppRelease, useCapabilities, useDevice, useMe } from '../api/hooks';
import { AppIcon } from '../components/AppIcon';
import { ChildBadge } from '../components/ChildBadge';
import { MessageTablets } from '../components/MessageTablets';
import { KtTierBadge, minAndroid } from '../kit';
import { DeviceAppsPanel } from './DeviceAppsPanel';
import { DeviceCapabilitiesPanel } from './DeviceCapabilitiesPanel';
import type { EndKind } from './DeviceEndModal';
import { DeviceLivePanel } from './DeviceLivePanel';
import { DevicePinPanel } from './DevicePinPanel';
import { DeviceScreenshotsPanel } from './DeviceScreenshotsPanel';
import { DeviceNetworkPanel } from './Dns';
import { describe, STATE } from './RightNow';
import { DeviceAssignmentPanel } from './rules/DeviceAssignmentPanel';

type Device = Schemas['Device'];

/** "5 min ago" plus the full time on hover. */
function When({ iso, empty = 'never' }: { iso?: string; empty?: string }) {
  if (!iso) return <Text size="sm">{empty}</Text>;
  const s = Math.round((Date.now() - Date.parse(iso)) / 1000);
  const rel =
    s < 60 ? 'just now' : s < 3600 ? `${Math.round(s / 60)} min ago` : s < 86400 ? `${Math.round(s / 3600)} h ago` : `${Math.round(s / 86400)} d ago`;
  return (
    <Tooltip label={new Date(iso).toLocaleString()}>
      <Text size="sm">{rel}</Text>
    </Tooltip>
  );
}

function Fact({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <Text size="xs" c="dimmed">
        {label}
      </Text>
      {typeof children === 'string' ? <Text size="sm">{children}</Text> : children}
    </div>
  );
}

export async function sendCommand(d: { id: string }, kind: string, label: string, payload?: Record<string, unknown>) {
  try {
    const cmd = await unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: d.id } }, body: { kind, payload } }));
    notifications.show({ message: `${label}: ${cmd.status === 'delivered' ? 'sent' : 'queued until the device connects'}`, color: 'green' });
  } catch (e) {
    notifications.show({ message: (e as Error).message, color: 'red' });
  }
}

/** Sets, changes or removes the tablet's screen lock (Device Owner only). The password is never shown again. */
function ScreenLock({ d }: { d: Device }) {
  const [pw, setPw] = useState('');
  const [cmdId, setCmdId] = useState<string | null>(null);
  const cmds = useQuery({
    queryKey: ['commands', d.id],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands', { params: { path: { id: d.id } } })),
    enabled: !!cmdId,
    refetchInterval: 3000,
  });
  const cmd = cmds.data?.items?.find((c) => c.id === cmdId);
  const result = cmd?.result as { message?: string; error?: string } | null | undefined;
  const isDO = d.controlTier === 'device_owner';
  async function apply(password: string) {
    try {
      const c = await unwrap(
        api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: d.id } }, body: { kind: 'set_lock_password', payload: { password } } }),
      );
      setCmdId(c.id);
      setPw('');
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }
  return (
    <Stack gap="xs">
      {!isDO && (
        <Text size="sm" c="dimmed">
          Changing the screen lock needs Device Owner.
        </Text>
      )}
      <Group align="flex-end" gap="xs">
        <PasswordInput
          label="New PIN or password"
          description="4 to 64 characters; digits only makes it a PIN. A pattern can't be set remotely, but it can be replaced or removed."
          value={pw}
          onChange={(e) => setPw(e.currentTarget.value)}
          disabled={!isDO}
          w={360}
          autoComplete="new-password"
        />
        <Button size="xs" variant="default" disabled={!isDO || pw.length < 4} onClick={() => apply(pw)}>
          Set
        </Button>
        <Button size="xs" variant="default" color="red" disabled={!isDO} onClick={() => apply('')}>
          Remove screen lock
        </Button>
      </Group>
      {cmd && (
        <Alert color={cmd.status === 'failed' ? 'red' : cmd.status === 'done' ? 'green' : 'gray'} p="xs">
          {cmd.status === 'done'
            ? (result?.message ?? 'Done')
            : cmd.status === 'failed'
              ? (result?.error ?? 'The tablet could not change its screen lock.')
              : 'Waiting for the tablet…'}
        </Alert>
      )}
    </Stack>
  );
}

function StatusTab({ d, onEnd }: { d: Device; onEnd: (k: EndKind) => void }) {
  const caps = useCapabilities();
  const latest = useAppRelease().data?.release?.versionName;
  const admin = useMe().data?.role === 'admin';
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 30_000);
    return () => clearInterval(t);
  }, []);
  const [messaging, setMessaging] = useState(false);
  const n = d.now;
  const loc = d.location;
  const tier = caps.data?.tiers?.find((t) => t.id === d.controlTier)?.name;
  return (
    <Stack>
      <Group gap="sm">
        <Badge color={d.online ? 'green' : 'gray'} variant="light">
          {d.online ? 'Connected now' : 'Not connected'}
        </Badge>
        <KtTierBadge tier={d.controlTier} label={tier} />
        {n && (
          <Badge color={STATE[n.state]?.color ?? 'gray'} variant="light">
            {describe(n, now)}
          </Badge>
        )}
      </Group>
      {n && (n.childId || n.package) && (
        <Group gap="xs">
          {n.childId && <ChildBadge childId={n.childId} />}
          {n.package && (
            <Group gap={6}>
              <AppIcon pkg={n.package} size={18} />
              <Text size="sm">{n.appLabel || n.package}</Text>
            </Group>
          )}
        </Group>
      )}
      <SimpleGrid cols={{ base: 2, sm: 3 }} spacing="md" verticalSpacing="sm">
        <Fact label="Model">{[d.manufacturer, d.model].filter(Boolean).join(' ') || '—'}</Fact>
        <Fact label="Android">{d.sdk ? minAndroid(d.sdk) : '—'}</Fact>
        <Fact label="Battery">{d.battery != null ? `${d.battery}%` : '—'}</Fact>
        {d.phoneNumber && <Fact label="Phone number">{d.phoneNumber}</Fact>}
        <Fact label="App version">
          <Group gap={6}>
            <Text size="sm" ff="monospace">
              {d.appVersion || '—'}
            </Text>
            {latest && d.platform === 'android' && d.appVersion && d.appVersion !== latest && (
              <Badge size="xs" variant="light">
                {latest} available
              </Badge>
            )}
          </Group>
        </Fact>
        <Fact label="Time zone">{d.timezone || '—'}</Fact>
        <Fact label="Set up">
          <When iso={d.enrolledAt} />
        </Fact>
      </SimpleGrid>
      <Divider label="Syncs" labelPosition="left" />
      <SimpleGrid cols={{ base: 2, sm: 4 }} spacing="md">
        <Fact label="Last contact">{d.online ? <Text size="sm">now</Text> : <When iso={d.lastSeenAt} />}</Fact>
        <Fact label="Connection">
          <Group gap={6}>
            <Tooltip label={CONNECTION_HELP[d.connection]} multiline w={260}>
              <Badge color={d.connection === 'online' ? 'green' : d.connection === 'asleep' ? 'yellow' : 'gray'} variant="light">
                {d.connection}
              </Badge>
            </Tooltip>
            {d.wake && d.connection !== 'online' && (
              <Button size="compact-xs" variant="subtle" onClick={() => void wakeNow(d.id)}>
                Wake now
              </Button>
            )}
          </Group>
        </Fact>
        <Fact label="Wake-ups">
          <Text size="sm">{d.wake === 'fcm' ? 'Firebase (FCM)' : d.wake === 'unifiedpush' ? 'UnifiedPush' : 'Not set up (check-ins only)'}</Text>
        </Fact>
        <Fact label="Rules fetched">
          <When iso={d.lastRulesAt} />
        </Fact>
        <Fact label="Rules revision">{d.rulesRevision != null ? String(d.rulesRevision) : '—'}</Fact>
        <Fact label="Time and history uploaded">
          <When iso={d.lastUploadAt} />
        </Fact>
        <Fact label="Status report">
          <When iso={n?.reportedAt} />
        </Fact>
      </SimpleGrid>
      <Divider label="Device" labelPosition="left" />
      <Group gap="xs">
        <Button size="xs" variant="default" onClick={() => sendCommand(d, 'sync', 'Sync')}>
          Sync now
        </Button>
        <Button size="xs" variant="default" onClick={() => sendCommand(d, 'lock', 'Lock screen')}>
          Lock screen
        </Button>
        <Button size="xs" variant="default" onClick={() => sendCommand(d, 'unlock_screen', 'Unlock screen')}>
          Unlock screen
        </Button>
        <Button size="xs" variant="default" onClick={() => sendCommand(d, 'update_app', 'Update app')}>
          Update app
        </Button>
        <Button size="xs" variant="default" onClick={() => setMessaging(true)}>
          Send a message…
        </Button>
      </Group>
      <MessageTablets opened={messaging} onClose={() => setMessaging(false)} deviceId={d.id} />
      <Divider label="Find this tablet" labelPosition="left" />
      <Group gap="xs">
        <Button size="xs" color="orange" variant="light" onClick={() => sendCommand(d, 'ring', 'Ring')}>
          Ring loudly
        </Button>
        <Button size="xs" variant="default" onClick={() => sendCommand(d, 'stop_ring', 'Stop ringing')}>
          Stop ringing
        </Button>
        <Button size="xs" variant="default" onClick={() => sendCommand(d, 'locate', 'Locate')}>
          Locate now
        </Button>
      </Group>
      <Text size="xs" c="dimmed">
        Ringing plays the alarm at full volume until someone taps Stop on the tablet, you press Stop ringing, or five minutes pass. The tablet sends
        its location whenever Android has a new fix; Locate now asks for one fresh fix.
      </Text>
      {loc ? (
        <Group gap="md">
          <Fact label="Last location">
            <Text size="sm" ff="monospace">
              {loc.lat.toFixed(5)}, {loc.lon.toFixed(5)}
              {loc.accuracyM != null ? ` ±${Math.round(loc.accuracyM)} m` : ''}
            </Text>
          </Fact>
          <Fact label="Taken">
            <When iso={loc.at} />
          </Fact>
          <Group gap="xs">
            <Button
              size="xs"
              variant="light"
              component="a"
              target="_blank"
              rel="noopener noreferrer"
              href={`https://www.openstreetmap.org/?mlat=${loc.lat}&mlon=${loc.lon}#map=17/${loc.lat}/${loc.lon}`}
            >
              OpenStreetMap
            </Button>
            <Button
              size="xs"
              variant="light"
              component="a"
              target="_blank"
              rel="noopener noreferrer"
              href={`https://www.google.com/maps/search/?api=1&query=${loc.lat},${loc.lon}`}
            >
              Google Maps
            </Button>
          </Group>
        </Group>
      ) : (
        <Text size="sm" c="dimmed">
          No location yet. The tablet needs the Location permission (Device Owner grants it) and Location turned on.
        </Text>
      )}
      {admin && (
        <>
          <Divider label="Screen lock" labelPosition="left" />
          <ScreenLock d={d} />
          <Divider label="Remove" labelPosition="left" color="red" />
          <Group gap="xs">
            <Button size="xs" color="red" variant="light" onClick={() => onEnd('offboard')}>
              Offboard (remove the app)…
            </Button>
            <Button size="xs" color="red" variant="light" onClick={() => onEnd('wipe')}>
              Erase tablet (factory reset)…
            </Button>
          </Group>
        </>
      )}
    </Stack>
  );
}

function RulesTab({ d }: { d: Device }) {
  const [showPin, setShowPin] = useState(false);
  const paused = d.now?.state === 'paused';
  return (
    <Stack>
      <Text size="sm" c="dimmed">
        The tablet holds rules revision {d.rulesRevision ?? '—'}. {paused ? 'Its rules are paused right now.' : ''}
      </Text>
      <Group gap="xs">
        <Button size="xs" variant="default" onClick={() => sendCommand(d, 'pause_restrictions', 'Unlock for 15 minutes', { minutes: 15 })}>
          Unlock apps 15 min
        </Button>
        <Button size="xs" variant="default" onClick={() => sendCommand(d, 'pause_restrictions', 'Unlock for 1 hour', { minutes: 60 })}>
          Unlock apps 1 hour
        </Button>
        <Button size="xs" variant={paused ? 'filled' : 'default'} onClick={() => sendCommand(d, 'resume_restrictions', 'Rules back on')}>
          Turn rules back on
        </Button>
      </Group>
      <Divider label="Who uses this tablet" labelPosition="left" />
      <DeviceAssignmentPanel deviceId={d.id} />
      <Divider label="Override PIN" labelPosition="left" />
      {showPin ? (
        <DevicePinPanel deviceId={d.id} />
      ) : (
        <Group>
          <Button size="xs" variant="default" onClick={() => setShowPin(true)}>
            Show override PIN
          </Button>
          <Text size="xs" c="dimmed">
            Viewing it is recorded in the audit log.
          </Text>
        </Group>
      )}
    </Stack>
  );
}

/**
 * One window per device: status and sync times, rules and pauses, apps, capabilities and the
 * screen. Tabs mount only while shown, so the PIN is fetched (and audited) and live sharing runs
 * only while their tab is open; the PIN only on request.
 */
export const CONNECTION_HELP: Record<string, string> = {
  online: 'Has a live connection now: commands arrive at once.',
  asleep: 'Missed at most two check-ins. Normal when the screen is off; it checks in about every 20 minutes, or sooner if it can be woken.',
  offline: 'Not heard from for over an hour. It may be off, out of battery, without network, or the app was stopped.',
};

async function wakeNow(id: string) {
  try {
    await unwrap(api.POST('/api/v1/devices/{id}/wake', { params: { path: { id } } }));
    notifications.show({ message: 'Wake-up sent. It should check in within a minute.', color: 'green' });
  } catch (e) {
    notifications.show({ message: (e as Error).message, color: 'red' });
  }
}

export function DevicePanel({ deviceId, onClose, onEnd }: { deviceId: string | null; onClose: () => void; onEnd: (d: Device, k: EndKind) => void }) {
  const { data: d } = useDevice(deviceId);
  const [tab, setTab] = useState<string | null>('status');
  useEffect(() => setTab('status'), [deviceId]);
  return (
    <Modal opened={deviceId != null} onClose={onClose} size="xl" title={d?.name ?? 'Device'}>
      {d && (
        <Tabs value={tab} onChange={setTab} keepMounted={false}>
          <Tabs.List mb="md">
            <Tabs.Tab value="status">Status</Tabs.Tab>
            <Tabs.Tab value="rules">Rules and pauses</Tabs.Tab>
            <Tabs.Tab value="apps">Apps</Tabs.Tab>
            <Tabs.Tab value="caps">Capabilities</Tabs.Tab>
            <Tabs.Tab value="network">Network</Tabs.Tab>
            <Tabs.Tab value="shots">Screenshots</Tabs.Tab>
            <Tabs.Tab value="live">Live screen</Tabs.Tab>
          </Tabs.List>
          <Tabs.Panel value="status">
            <StatusTab d={d} onEnd={(k) => onEnd(d, k)} />
          </Tabs.Panel>
          <Tabs.Panel value="rules">
            <RulesTab d={d} />
          </Tabs.Panel>
          <Tabs.Panel value="apps">
            <DeviceAppsPanel deviceId={d.id} />
          </Tabs.Panel>
          <Tabs.Panel value="caps">
            <DeviceCapabilitiesPanel deviceId={d.id} />
          </Tabs.Panel>
          <Tabs.Panel value="network">
            <DeviceNetworkPanel deviceId={d.id} controlTier={d.controlTier} />
          </Tabs.Panel>
          <Tabs.Panel value="shots">
            <DeviceScreenshotsPanel deviceId={d.id} />
          </Tabs.Panel>
          <Tabs.Panel value="live">
            <DeviceLivePanel deviceId={d.id} />
          </Tabs.Panel>
        </Tabs>
      )}
    </Modal>
  );
}
