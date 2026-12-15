import { Button, Group, NumberInput, Popover, Select, Stack, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap } from '../api/client';
import { useDevices } from '../api/hooks';

/** Gives a child bonus minutes or takes minutes away on one tablet. */
export function AdjustTime({ childId, childName }: { childId: string; childName: string }) {
  const qc = useQueryClient();
  const devices = useDevices().data?.items ?? [];
  const [open, setOpen] = useState(false);
  const [minutes, setMinutes] = useState<number | string>(15);
  const [device, setDevice] = useState<string | null>(null);
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState(false);

  async function send(sign: 1 | -1) {
    const m = Number(minutes);
    if (!(m > 0)) return;
    setBusy(true);
    try {
      await unwrap(
        api.POST('/api/v1/children/{id}/adjust-time', {
          params: { path: { id: childId } },
          body: { minutes: sign * m, deviceId: device ?? undefined, note: note || undefined },
        }),
      );
      notifications.show({ color: 'green', message: sign > 0 ? `Sent ${m} extra min to ${childName}.` : `Taking ${m} min from ${childName}.` });
      setOpen(false);
      setNote('');
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    } finally {
      setBusy(false);
      qc.invalidateQueries({ queryKey: ['devices'] });
    }
  }

  return (
    <Popover opened={open} onChange={setOpen} width={280} position="bottom-end" withArrow trapFocus>
      <Popover.Target>
        <Button size="compact-xs" variant="light" onClick={() => setOpen((o) => !o)}>
          ± Time
        </Button>
      </Popover.Target>
      <Popover.Dropdown>
        <Stack gap="xs">
          <NumberInput label="Minutes" min={0.25} max={240} step={0.25} decimalScale={2} value={minutes} onChange={setMinutes} />
          <Select
            label="Tablet"
            placeholder="The one they are using"
            clearable
            data={devices.map((d) => ({ value: d.id, label: d.name }))}
            value={device}
            onChange={setDevice}
            comboboxProps={{ withinPortal: false }}
          />
          <TextInput
            label="Note for the child"
            placeholder="Optional"
            maxLength={200}
            value={note}
            onChange={(e) => setNote(e.currentTarget.value)}
          />
          <Text size="xs" c="dimmed">
            Changes the current time-limited window. Outside one, extra time unlocks apps for that long.
          </Text>
          <Group grow>
            <Button size="xs" color="green" loading={busy} onClick={() => send(1)}>
              Add
            </Button>
            <Button size="xs" color="red" variant="light" loading={busy} onClick={() => send(-1)}>
              Take away
            </Button>
          </Group>
        </Stack>
      </Popover.Dropdown>
    </Popover>
  );
}
