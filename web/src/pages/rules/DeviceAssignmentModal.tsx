import { Button, Group, Modal, MultiSelect, Radio, Select, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useChildren } from '../../api/hooks';
import { fail } from './shared';

type Assignment = Schemas['Assignment'];

/** Which children use a tablet, and who is assumed when nobody picks. */
export function DeviceAssignmentModal({ deviceId, onClose }: { deviceId: string | null; onClose: () => void }) {
  const children = useChildren();
  const [a, setA] = useState<Assignment | null>(null);
  useEffect(() => {
    setA(null);
    if (!deviceId) return;
    unwrap(api.GET('/api/v1/devices/{id}/assignment', { params: { path: { id: deviceId } } }))
      .then((r) => setA({ ...r, childIds: r.childIds ?? [] }))
      .catch(fail);
  }, [deviceId]);
  const options = (children.data?.items ?? []).map((c) => ({ value: c.id, label: c.name }));

  async function save() {
    try {
      await unwrap(api.PUT('/api/v1/devices/{id}/assignment', { params: { path: { id: deviceId! } }, body: a! }));
      notifications.show({ message: 'Saved. The tablet picks it up at its next sync.', color: 'green' });
      onClose();
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Modal opened={deviceId != null} onClose={onClose} title="Who uses this tablet">
      {a && (
        <Stack>
          <MultiSelect
            label="Children"
            description="Leave empty for every child"
            data={options}
            value={a.childIds ?? []}
            onChange={(v) => setA({ ...a, childIds: v })}
          />
          <Radio.Group label="When the tablet is unlocked" value={a.loginMode} onChange={(v) => setA({ ...a, loginMode: v as Assignment['loginMode'] })}>
            <Stack gap={4} mt={4}>
              <Radio value="default_child" label="Use the default child" />
              <Radio value="ask" label="Ask who is using it (coming to the tablet app)" />
            </Stack>
          </Radio.Group>
          <Select
            label="Default child"
            clearable
            data={options}
            value={a.defaultChildId || null}
            onChange={(v) => setA({ ...a, defaultChildId: v ?? undefined })}
          />
          {!a.defaultChildId && options.length > 1 && (
            <Text size="xs" c="yellow">
              With more than one child and no default, the tablet blocks apps until a child is chosen.
            </Text>
          )}
          <Group justify="flex-end">
            <Button onClick={save}>Save</Button>
          </Group>
        </Stack>
      )}
    </Modal>
  );
}
