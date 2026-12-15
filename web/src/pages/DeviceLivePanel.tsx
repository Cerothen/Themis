import { Alert, Button, Group, Image, Loader, Select, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMe } from '../api/hooks';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { api, unwrap } from '../api/client';

type Input = {
  kind: 'tap' | 'long_press' | 'swipe' | 'back' | 'home' | 'recents' | 'notifications';
  x?: number;
  y?: number;
  x2?: number;
  y2?: number;
  durationMs?: number;
};

/** Live view with a Connect button: nothing starts until the guardian connects, view only or with control. */
export function DeviceLivePanel({ deviceId }: { deviceId: string | null }) {
  const admin = useMe().data?.role === 'admin';
  const [mode, setMode] = useState<'view' | 'control'>('view');
  const [session, setSession] = useState<{ device: string; control: boolean } | null>(null);
  useEffect(() => setSession(null), [deviceId]);
  if (!deviceId) return null;
  if (!session || session.device !== deviceId)
    return (
      <Stack align="center" py="lg">
        <Text size="sm" c="dimmed">
          The tablet shares its screen only while you are connected. The child sees a notice the whole time.
        </Text>
        <Group align="end">
          <Select
            label="Session"
            data={[
              { value: 'view', label: 'View only' },
              { value: 'control', label: 'View and control', disabled: !admin },
            ]}
            value={mode}
            onChange={(v) => setMode((v as 'view' | 'control') ?? 'view')}
            allowDeselect={false}
            w={200}
          />
          <Button onClick={() => setSession({ device: deviceId, control: mode === 'control' })}>Connect</Button>
        </Group>
      </Stack>
    );
  return <LiveSession deviceId={deviceId} control={session.control} onDisconnect={() => setSession(null)} />;
}

/**
 * Watches a tablet's screen live (about one frame a second). Connecting starts sharing;
 * disconnecting, or 30 s without anyone watching, stops it.
 */
function LiveSession({ deviceId, control, onDisconnect }: { deviceId: string; control: boolean; onDisconnect: () => void }) {
  const [cmdId, setCmdId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [src, setSrc] = useState<string | null>(null);
  const [at, setAt] = useState<Date | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const urlRef = useRef<string | null>(null);

  useEffect(() => {
    let stopped = false;
    setError(null);
    setSrc(null);
    unwrap(
      api.POST('/api/v1/devices/{id}/commands', {
        params: { path: { id: deviceId } },
        body: { kind: 'start_live_share', payload: control ? { control: true } : undefined },
      }),
    )
      .then((c) => setCmdId(c.id))
      .catch((e) => setError((e as Error).message));
    const timer = setInterval(async () => {
      setNow(Date.now());
      try {
        const res = await fetch(`/api/v1/devices/${encodeURIComponent(deviceId)}/live/frame`, { cache: 'no-store' });
        if (!res.ok || stopped) return;
        const url = URL.createObjectURL(await res.blob());
        if (urlRef.current) URL.revokeObjectURL(urlRef.current);
        urlRef.current = url;
        setSrc(url);
        setAt(new Date());
      } catch {
        /* keep trying */
      }
    }, 1000);
    return () => {
      stopped = true;
      clearInterval(timer);
      if (urlRef.current) URL.revokeObjectURL(urlRef.current);
      urlRef.current = null;
      setCmdId(null);
      api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: deviceId } }, body: { kind: 'stop_live_share' } }).catch(() => {});
    };
  }, [deviceId, control]);

  // Show why the tablet refused (old Android, accessibility off).
  const cmds = useQuery({
    queryKey: ['commands', deviceId],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands', { params: { path: { id: deviceId! } } })),
    enabled: !!deviceId && !!cmdId && !src,
    refetchInterval: 3000,
  });
  const cmd = cmds.data?.items?.find((c) => c.id === cmdId);
  const refused = cmd?.status === 'failed' ? ((cmd.result as { error?: string } | null)?.error ?? 'The tablet could not share its screen.') : null;
  const stale = at && now - at.getTime() > 10_000;
  const viewOnlyNote = (cmd?.result as { message?: string } | null)?.message;

  async function send(input: Input) {
    const r = await api.POST('/api/v1/devices/{id}/live/input', { params: { path: { id: deviceId } }, body: input });
    if (r.error) notifications.show({ color: 'red', message: (r.error as { detail?: string }).detail ?? 'Input failed' });
  }
  const down = useRef<{ x: number; y: number; t: number } | null>(null);
  const frac = (e: React.PointerEvent<HTMLDivElement>) => {
    const img = e.currentTarget.querySelector('img');
    const b = (img ?? e.currentTarget).getBoundingClientRect();
    return { x: Math.min(1, Math.max(0, (e.clientX - b.left) / b.width)), y: Math.min(1, Math.max(0, (e.clientY - b.top) / b.height)) };
  };
  const onDown = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!control) return;
    e.preventDefault();
    down.current = { ...frac(e), t: Date.now() };
  };
  const onUp = (e: React.PointerEvent<HTMLDivElement>) => {
    const d = down.current;
    down.current = null;
    if (!control || !d) return;
    const p = frac(e);
    const ms = Date.now() - d.t;
    const moved = Math.hypot(p.x - d.x, p.y - d.y) > 0.02;
    if (moved) send({ kind: 'swipe', x: d.x, y: d.y, x2: p.x, y2: p.y, durationMs: Math.min(3000, Math.max(100, ms)) });
    else send({ kind: ms > 500 ? 'long_press' : 'tap', x: d.x, y: d.y });
  };

  return (
    <>
      <Stack align="center">
        {(error || refused) && (
          <Alert color="red" w="100%">
            {error || refused}
          </Alert>
        )}
        {!src && !error && !refused && (
          <Group gap="xs">
            <Loader size="xs" />
            <Text size="sm">{cmd?.status === 'queued' ? 'Waiting for the tablet to connect…' : 'Starting…'}</Text>
          </Group>
        )}
        {src && (
          <div
            onPointerDown={onDown}
            onPointerUp={onUp}
            style={{ cursor: control ? 'pointer' : 'default', touchAction: control ? 'none' : 'auto', userSelect: 'none', display: 'inline-block' }}
          >
            <Image src={src} alt="Live screen" mah={600} fit="contain" radius="sm" draggable={false} />
          </div>
        )}
        {control && src && (
          <Group gap="xs">
            <Button size="xs" variant="default" onClick={() => send({ kind: 'back' })}>
              Back
            </Button>
            <Button size="xs" variant="default" onClick={() => send({ kind: 'home' })}>
              Home
            </Button>
            <Button size="xs" variant="default" onClick={() => send({ kind: 'recents' })}>
              Recent apps
            </Button>
            <Button size="xs" variant="default" onClick={() => send({ kind: 'notifications' })}>
              Notifications
            </Button>
          </Group>
        )}
        {viewOnlyNote && <Alert color="yellow">{viewOnlyNote}</Alert>}
        <Button size="xs" color="red" variant="light" onClick={onDisconnect}>
          Disconnect
        </Button>
        <Text size="xs" c="dimmed">
          {stale
            ? 'The tablet stopped sending. It may be asleep or offline.'
            : control
              ? 'Click to tap, hold to long-press, drag to swipe. The screen updates about once a second. The child sees that you are in control.'
              : 'About one frame a second. The child sees a notice while you watch; sharing stops when you disconnect.'}
        </Text>
      </Stack>
    </>
  );
}
