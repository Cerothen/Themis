import { Alert, Button, Group, Image, Loader, Modal, ScrollArea, SimpleGrid, Stack, Text, UnstyledButton } from '@mantine/core';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap } from '../api/client';

const imageUrl = (id: string) => `/api/v1/screenshots/${encodeURIComponent(id)}`;

function errorOf(result: unknown): string | undefined {
  const e = (result as { error?: unknown } | null)?.error;
  return typeof e === 'string' ? e : undefined;
}

/**
 * Takes a screenshot of a tablet on request and shows the recent ones (kept 30 days).
 * The child sees a notification each time.
 */
export function DeviceScreenshotsModal({ deviceId, onClose }: { deviceId: string | null; onClose: () => void }) {
  const qc = useQueryClient();
  const [pending, setPending] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);

  const shots = useQuery({
    queryKey: ['screenshots', deviceId],
    queryFn: () => unwrap(api.GET('/api/v1/screenshots', { params: { query: { device: deviceId!, limit: 30 } } })),
    enabled: !!deviceId,
  });
  // While a request is out, watch its command until the tablet answers.
  const cmds = useQuery({
    queryKey: ['commands', deviceId],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands', { params: { path: { id: deviceId! } } })),
    enabled: !!deviceId && !!pending,
    refetchInterval: pending ? 3000 : false,
  });
  const cmd = cmds.data?.items?.find((c) => c.id === pending);

  useEffect(() => {
    if (!cmd || (cmd.status !== 'done' && cmd.status !== 'failed' && cmd.status !== 'cancelled')) return;
    setPending(null);
    if (cmd.status === 'done') {
      const id = (cmd.result as { screenshotId?: string } | null)?.screenshotId;
      if (id) setSelected(id);
      qc.invalidateQueries({ queryKey: ['screenshots', deviceId] });
    } else {
      setError(errorOf(cmd.result) ?? 'The tablet could not take a screenshot.');
    }
  }, [cmd, deviceId, qc]);

  useEffect(() => {
    if (deviceId == null) {
      setPending(null);
      setError(null);
      setSelected(null);
    }
  }, [deviceId]);

  async function take() {
    setError(null);
    try {
      const c = await unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: deviceId! } }, body: { kind: 'screenshot' } }));
      setPending(c.id);
    } catch (e) {
      setError((e as Error).message);
    }
  }

  const items = shots.data?.items ?? [];
  const current = selected ?? items[0]?.id ?? null;
  const currentShot = items.find((s) => s.id === current);

  return (
    <Modal opened={deviceId != null} onClose={onClose} title="Screenshots" size="xl">
      <Stack>
        <Group justify="space-between">
          <Text size="sm" c="dimmed">
            The child sees a notice each time. Screenshots are kept for 30 days.
          </Text>
          <Button onClick={take} loading={!!pending}>
            Take screenshot
          </Button>
        </Group>
        {pending && (
          <Group gap="xs">
            <Loader size="xs" />
            <Text size="sm">{cmd?.status === 'queued' ? 'Waiting for the tablet to connect…' : 'Waiting for the tablet…'}</Text>
          </Group>
        )}
        {error && (
          <Alert color="red" withCloseButton onClose={() => setError(null)}>
            {error}
          </Alert>
        )}
        {current && (
          <Stack gap={4} align="center">
            <Image src={imageUrl(current)} alt="Screenshot" mah={520} fit="contain" radius="sm" />
            {currentShot && (
              <Text size="xs" c="dimmed">
                {new Date(currentShot.takenAt).toLocaleString()}
              </Text>
            )}
          </Stack>
        )}
        {shots.data && items.length === 0 && !pending && (
          <Text size="sm" c="dimmed">
            No screenshots yet. Screenshots need Android 11 or newer with the accessibility service on.
          </Text>
        )}
        {items.length > 1 && (
          <ScrollArea type="auto">
            <SimpleGrid cols={{ base: 4, sm: 6 }} spacing="xs">
              {items.map((s) => (
                <UnstyledButton
                  key={s.id}
                  onClick={() => setSelected(s.id)}
                  style={{ outline: s.id === current ? '2px solid var(--mantine-primary-color-filled)' : undefined, borderRadius: 4 }}
                  aria-label={`Screenshot from ${new Date(s.takenAt).toLocaleString()}`}
                >
                  <Image src={imageUrl(s.id)} alt="" h={72} fit="cover" radius="xs" />
                </UnstyledButton>
              ))}
            </SimpleGrid>
          </ScrollArea>
        )}
      </Stack>
    </Modal>
  );
}
