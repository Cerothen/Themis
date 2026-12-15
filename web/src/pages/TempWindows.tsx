import { Badge, Button, Group, NumberInput, Select, Stack, Switch, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { useChildren, useMe } from '../api/hooks';
import { ChildBadge } from '../components/ChildBadge';

type Win = Schemas['TempWindow'];

export const TEMP_MODES = [
  { value: 'unlimited', label: 'No limit' },
  { value: 'fixed', label: 'Time limited (fixed)' },
  { value: 'flexible', label: 'Time limited (can earn more)' },
  { value: 'no_access', label: 'No access' },
  { value: 'pause', label: 'Restrictions off (pause)' },
];
const modeLabel = (m: string) => TEMP_MODES.find((x) => x.value === m)?.label ?? m;

const leftText = (iso: string) => {
  const m = Math.max(0, Math.round((Date.parse(iso) - Date.now()) / 60_000));
  return m >= 60 ? `${Math.floor(m / 60)} h ${m % 60} min left` : `${m} min left`;
};

const toast = (e: unknown) => notifications.show({ color: 'red', message: (e as Error).message });

/** Temporary windows that are running now, for one child or every child. */
export function useTempWindows(child?: string) {
  return useQuery({
    queryKey: ['temp-windows', child ?? ''],
    queryFn: () => unwrap(api.GET('/api/v1/temp-windows', { params: { query: { child, hours: 0 } } })).then((r) => r.items ?? []),
    refetchInterval: 60_000,
  });
}

function Running({ w, showChild, canEdit }: { w: Win; showChild: boolean; canEdit: boolean }) {
  const qc = useQueryClient();
  const [end, setEnd] = useState<string | null>(null);
  async function setEndsAt(endsAt: string) {
    try {
      await unwrap(api.PATCH('/api/v1/temp-windows/{id}', { params: { path: { id: w.id } }, body: { endsAt } }));
      qc.invalidateQueries({ queryKey: ['temp-windows'] });
      setEnd(null);
    } catch (e) {
      toast(e);
    }
  }
  return (
    <Stack gap={4}>
      <Group gap="xs">
        {showChild && <ChildBadge childId={w.childId} />}
        <Badge color={w.mode === 'no_access' ? 'red' : 'grape'}>{modeLabel(w.mode)}</Badge>
        {(w.mode === 'fixed' || w.mode === 'flexible') && <Text size="sm">{w.limitMinutes} min</Text>}
        <Text size="sm">
          until {new Date(w.endsAt).toLocaleString([], { weekday: 'short', hour: 'numeric', minute: '2-digit' })} ({leftText(w.endsAt)})
        </Text>
        {w.source === 'device' && (
          <Text size="xs" c="dimmed">
            started on {w.deviceName ?? 'a tablet'}
          </Text>
        )}
      </Group>
      {canEdit && (
        <Group gap="xs" align="end">
          <Button size="xs" color="red" variant="light" onClick={() => setEndsAt(new Date().toISOString())}>
            End now
          </Button>
          <TextInput
            size="xs"
            type="datetime-local"
            aria-label="New end time"
            value={end ?? ''}
            onChange={(e) => setEnd(e.currentTarget.value || null)}
            w={210}
          />
          {end && (
            <Button size="xs" onClick={() => setEndsAt(new Date(end).toISOString())}>
              Set end
            </Button>
          )}
        </Group>
      )}
    </Stack>
  );
}

/** Starts a window now for one child, above every schedule, and lists the running ones. */
export function TempWindowPanel({ childId }: { childId?: string }) {
  const role = useMe().data?.role;
  const canEdit = role === 'admin' || role === 'approver';
  const kids = useChildren().data?.items ?? [];
  const list = useTempWindows(childId).data ?? [];
  const qc = useQueryClient();
  const [who, setWho] = useState<string | null>(childId ?? null);
  const [mode, setMode] = useState('unlimited');
  const [hours, setHours] = useState<number>(1);
  const [minutes, setMinutes] = useState<number>(0);
  const [limit, setLimit] = useState<number>(30);
  const [earn, setEarn] = useState(true);
  const [busy, setBusy] = useState(false);
  const total = hours * 60 + minutes;
  const target = childId ?? who;
  const limited = mode === 'fixed' || mode === 'flexible';

  async function start() {
    if (!target) return;
    setBusy(true);
    try {
      await unwrap(
        api.POST('/api/v1/children/{id}/temp-windows', {
          params: { path: { id: target } },
          body: { mode: mode as Win['mode'], minutes: total, limitMinutes: limited ? limit : 0, allowEarning: mode === 'flexible' && earn },
        }),
      );
      qc.invalidateQueries({ queryKey: ['temp-windows'] });
      notifications.show({ color: 'green', message: 'Started. Tablets pick it up at once when online.' });
    } catch (e) {
      toast(e);
    } finally {
      setBusy(false);
    }
  }

  return (
    <Stack>
      {list.length === 0 ? (
        <Text size="sm" c="dimmed">
          No temporary window is running.
        </Text>
      ) : (
        list.map((w) => <Running key={w.id} w={w} showChild={!childId} canEdit={canEdit} />)
      )}
      {canEdit && (
        <Stack gap="xs">
          <Text size="sm" fw={500}>
            Start a temporary window now
          </Text>
          <Text size="xs" c="dimmed">
            It outranks every schedule and holiday until it ends, and replaces a running one for the same child.
          </Text>
          <Group align="end" gap="xs">
            {!childId && <Select label="Child" data={kids.map((k) => ({ value: k.id, label: k.name }))} value={who} onChange={setWho} w={160} />}
            <Select label="Mode" data={TEMP_MODES} value={mode} onChange={(v) => setMode(v ?? 'unlimited')} allowDeselect={false} w={240} />
            <NumberInput label="Hours" value={hours} onChange={(v) => setHours(Number(v) || 0)} min={0} max={168} w={90} />
            <NumberInput label="Minutes" value={minutes} onChange={(v) => setMinutes(Number(v) || 0)} min={0} max={59} w={90} />
            {limited && <NumberInput label="Limit (min)" value={limit} onChange={(v) => setLimit(Number(v) || 0)} min={0} max={1440} w={110} />}
            {mode === 'flexible' && <Switch label="Can earn" checked={earn} onChange={(e) => setEarn(e.currentTarget.checked)} />}
            <Button onClick={start} loading={busy} disabled={!target || total < 1 || total > 10080}>
              Start
            </Button>
          </Group>
        </Stack>
      )}
    </Stack>
  );
}
