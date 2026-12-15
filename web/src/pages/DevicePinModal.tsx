import { Button, Group, Modal, Stack, Text, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useEffect, useState } from 'react';
import { api, unwrap } from '../api/client';

/** Shows a device's override PIN (each view is audited) and can replace it. */
export function DevicePinModal({ deviceId, onClose }: { deviceId: string | null; onClose: () => void }) {
  const [pin, setPin] = useState<{ pin: string; rotatedAt: string } | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setPin(null);
    if (!deviceId) return;
    unwrap(api.GET('/api/v1/devices/{id}/pin', { params: { path: { id: deviceId } } }))
      .then(setPin)
      .catch((e) => notifications.show({ message: (e as Error).message, color: 'red' }));
  }, [deviceId]);

  async function rotate() {
    setBusy(true);
    try {
      setPin(await unwrap(api.POST('/api/v1/devices/{id}/pin/rotate', { params: { path: { id: deviceId! } } })));
      notifications.show({ message: 'New PIN set. The tablet picks it up at its next sync.', color: 'green' });
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal opened={deviceId != null} onClose={onClose} title="Override PIN">
      <Stack>
        <Text size="sm">
          On the tablet, open the app and tap Enter override PIN. It pauses the rules for a while or opens admin mode, which
          can release full control.
        </Text>
        <Title order={2} ff="monospace" ta="center" lts={6}>
          {pin?.pin ?? '······'}
        </Title>
        {pin && (
          <Text size="xs" c="dimmed" ta="center">
            Set {new Date(pin.rotatedAt).toLocaleString()}. Viewing it is recorded in the audit log.
          </Text>
        )}
        <Group justify="flex-end">
          <Button variant="default" onClick={rotate} loading={busy}>
            Set a new PIN
          </Button>
          <Button onClick={onClose}>Done</Button>
        </Group>
      </Stack>
    </Modal>
  );
}
