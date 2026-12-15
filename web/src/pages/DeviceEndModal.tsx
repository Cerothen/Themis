import { Alert, Button, Group, List, Modal, Stack, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';

type Device = Schemas['Device'];
export type EndKind = 'offboard' | 'wipe';

/** Confirms offboarding (remove the app) or erasing (factory reset) a tablet. */
export function DeviceEndModal({ device, kind, onClose }: { device: Device | null; kind: EndKind; onClose: () => void }) {
  const [typed, setTyped] = useState('');
  const [busy, setBusy] = useState(false);
  useEffect(() => setTyped(''), [device, kind]);
  const wipe = kind === 'wipe';

  async function go() {
    if (!device) return;
    setBusy(true);
    try {
      const cmd = await unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: device.id } }, body: { kind } }));
      notifications.show({
        color: 'green',
        message: `${device.name}: ${cmd.status === 'delivered' ? 'sent' : 'queued until it connects'}. It disappears from this list once the tablet confirms.`,
      });
      onClose();
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal opened={device != null} onClose={onClose} title={wipe ? `Erase ${device?.name ?? ''}?` : `Offboard ${device?.name ?? ''}?`}>
      <Stack>
        {wipe ? (
          <Alert color="red" title="This deletes everything on the tablet">
            The tablet resets to factory settings: every app, account, photo and file on it is gone. This can't be undone.
          </Alert>
        ) : (
          <>
            <Text size="sm">The tablet will:</Text>
            <List size="sm" spacing={4}>
              <List.Item>Lift every rule and lock, and give up Device Owner and device admin</List.Item>
              <List.Item>Remove the management app with no one touching it, when it was set up with the secure-settings permission and wireless debugging still trusts it</List.Item>
              <List.Item>Otherwise show a prompt that needs one tap on the tablet to finish removing the app</List.Item>
            </List>
            <Text size="sm">Its apps and data stay. The server forgets the tablet, its screenshots and history once it confirms.</Text>
          </>
        )}
        <TextInput
          label={`Type the tablet's name (${device?.name ?? ''}) to confirm`}
          value={typed}
          onChange={(e) => setTyped(e.currentTarget.value)}
          data-autofocus
        />
        <Group justify="flex-end">
          <Button variant="default" onClick={onClose}>
            Cancel
          </Button>
          <Button color="red" loading={busy} disabled={typed.trim() !== device?.name} onClick={go}>
            {wipe ? 'Erase tablet' : 'Offboard'}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
