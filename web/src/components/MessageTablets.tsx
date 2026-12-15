import { Button, Checkbox, Group, Modal, Stack, Switch, Text, TextInput, Textarea } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useState } from 'react';
import { api, unwrap } from '../api/client';
import { useDevices } from '../api/hooks';

/**
 * Sends a message to one or more tablets: a notification, or a full-screen popup the child has
 * to close. With no deviceId the guardian picks tablets (all by default), for a blast.
 */
export function MessageTablets({ opened, onClose, deviceId }: { opened: boolean; onClose: () => void; deviceId?: string }) {
  const all = useDevices().data?.items ?? [];
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [fullScreen, setFullScreen] = useState(false);
  const [picked, setPicked] = useState<string[] | null>(null);
  const [busy, setBusy] = useState(false);
  const targets = deviceId ? [deviceId] : (picked ?? all.map((d) => d.id));

  async function send() {
    setBusy(true);
    let ok = 0;
    const failed: string[] = [];
    for (const id of targets) {
      try {
        await unwrap(
          api.POST('/api/v1/devices/{id}/commands', { params: { path: { id } }, body: { kind: 'message', payload: { title, body, fullScreen } } }),
        );
        ok++;
      } catch (e) {
        failed.push(`${all.find((d) => d.id === id)?.name ?? id}: ${(e as Error).message}`);
      }
    }
    setBusy(false);
    if (ok) notifications.show({ color: 'green', message: `Message sent to ${ok} tablet${ok === 1 ? '' : 's'} (queued for any not connected)` });
    if (failed.length) notifications.show({ color: 'red', message: failed.join('; ') });
    if (!failed.length) {
      setTitle('');
      setBody('');
      onClose();
    }
  }

  return (
    <Modal opened={opened} onClose={onClose} title={deviceId ? 'Send a message' : 'Message tablets'}>
      <Stack>
        <TextInput label="Title" maxLength={80} required value={title} onChange={(e) => setTitle(e.currentTarget.value)} data-autofocus />
        <Textarea label="Message" maxLength={1000} autosize minRows={2} value={body} onChange={(e) => setBody(e.currentTarget.value)} />
        <Switch
          label="Full-screen popup"
          description="Covers the screen, even the lock screen, until it is closed. Off: an ordinary notification."
          checked={fullScreen}
          onChange={(e) => setFullScreen(e.currentTarget.checked)}
        />
        {!deviceId && (
          <Stack gap={4}>
            <Text size="sm" fw={500}>
              Tablets
            </Text>
            {all.map((d) => (
              <Checkbox
                key={d.id}
                label={d.name}
                checked={targets.includes(d.id)}
                onChange={(e) => {
                  const on = e.currentTarget.checked;
                  setPicked(on ? [...targets, d.id] : targets.filter((x) => x !== d.id));
                }}
              />
            ))}
          </Stack>
        )}
        <Group justify="flex-end">
          <Button onClick={send} loading={busy} disabled={!title.trim() || targets.length === 0}>
            Send{targets.length > 1 ? ` to ${targets.length}` : ''}
          </Button>
        </Group>
      </Stack>
    </Modal>
  );
}
