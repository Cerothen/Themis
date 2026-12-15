import { Alert, Group, Image, Loader, Modal, Stack, Text } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { api, unwrap } from '../api/client';

/**
 * Watches a tablet's screen live (about one frame a second). Opening starts sharing; closing,
 * or 30 s without anyone watching, stops it. The child sees a notice the whole time.
 */
export function DeviceLiveModal({ deviceId, onClose }: { deviceId: string | null; onClose: () => void }) {
  const [cmdId, setCmdId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [src, setSrc] = useState<string | null>(null);
  const [at, setAt] = useState<Date | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const urlRef = useRef<string | null>(null);

  useEffect(() => {
    if (!deviceId) return;
    let stopped = false;
    setError(null);
    setSrc(null);
    unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: deviceId } }, body: { kind: 'start_live_share' } }))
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
  }, [deviceId]);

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

  return (
    <Modal opened={deviceId != null} onClose={onClose} title="Live screen" size="xl">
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
        {src && <Image src={src} alt="Live screen" mah={600} fit="contain" radius="sm" />}
        <Text size="xs" c="dimmed">
          {stale ? 'The tablet stopped sending. It may be asleep or offline.' : 'About one frame a second. The child sees a notice while you watch; sharing stops when you close this.'}
        </Text>
      </Stack>
    </Modal>
  );
}
