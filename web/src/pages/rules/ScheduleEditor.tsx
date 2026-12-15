import {
  ActionIcon,
  Button,
  Card,
  Checkbox,
  Chip,
  Group,
  MultiSelect,
  NumberInput,
  Select,
  Stack,
  Switch,
  Text,
  TextInput,
  Tooltip,
} from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconPlus, IconTrash } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useAllSchedules, useAppGroups, useChildren, useSchedules } from '../../api/hooks';
import { ChildBadge } from '../../components/ChildBadge';
import { fail } from './shared';

type Schedule = Schemas['Schedule'];
type Window = Schemas['Window'];

const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
const MODES = [
  { value: 'unlimited', label: 'Unlimited' },
  { value: 'fixed', label: 'Time limit' },
  { value: 'flexible', label: 'Time limit, can earn more' },
  { value: 'no_access', label: 'No access' },
];

const newWindow = (): Window => ({
  days: 0b0011111,
  start: '15:00',
  end: '20:00',
  mode: 'fixed',
  limitMinutes: 60,
  scope: 'device',
});

/** One time window: days, hours, what's allowed and what counts. */
function WindowRow({ w, onChange, onRemove }: { w: Window; onChange: (w: Window) => void; onRemove: () => void }) {
  const groups = useAppGroups();
  const set = (patch: Partial<Window>) => onChange({ ...w, ...patch });
  const limited = w.mode === 'fixed' || w.mode === 'flexible';
  return (
    <Card withBorder padding="sm">
      <Stack gap="xs">
        <Group justify="space-between" wrap="nowrap">
          <Chip.Group
            multiple
            value={DAYS.filter((_, i) => w.days & (1 << i))}
            onChange={(v) =>
              set({
                days: DAYS.reduce((m, d, i) => (v.includes(d) ? m | (1 << i) : m), 0),
              })
            }
          >
            <Group gap={4}>
              {DAYS.map((d) => (
                <Chip key={d} value={d} size="xs">
                  {d}
                </Chip>
              ))}
            </Group>
          </Chip.Group>
          <Tooltip label="Remove window">
            <ActionIcon variant="subtle" color="red" onClick={onRemove} aria-label="Remove window">
              <IconTrash size={16} />
            </ActionIcon>
          </Tooltip>
        </Group>
        <Group gap="xs" align="flex-end">
          <TextInput type="time" label="From" value={w.start} onChange={(e) => set({ start: e.currentTarget.value })} w={150} />
          <TextInput type="time" label="To" value={w.end} onChange={(e) => set({ end: e.currentTarget.value })} w={150} />
          <Select
            label="Allowed"
            data={MODES}
            value={w.mode}
            onChange={(v) =>
              v &&
              set({
                mode: v as Window['mode'],
                lockStatusBar: v === 'no_access' && w.lockStatusBar,
              })
            }
            w={220}
            allowDeselect={false}
          />
          {limited && (
            <NumberInput
              label="Minutes"
              min={0}
              max={1440}
              value={w.limitMinutes ?? 0}
              onChange={(v) => set({ limitMinutes: Number(v) || 0 })}
              w={100}
            />
          )}
          {limited && (
            <Select
              label="Counts"
              w={200}
              allowDeselect={false}
              value={w.scope === 'group' ? (w.groupId ?? '') : ''}
              data={[
                { value: '', label: 'All apps' },
                ...(groups.data?.items ?? []).map((g) => ({
                  value: g.id,
                  label: `Only ${g.name}`,
                })),
              ]}
              onChange={(v) => set(v ? { scope: 'group', groupId: v } : { scope: 'device', groupId: undefined })}
            />
          )}
        </Group>
        {w.end <= w.start && (
          <Text size="xs" c="dimmed">
            Runs past midnight, ending at {w.end} the next day.
          </Text>
        )}
        <Group gap="lg">
          {w.mode === 'flexible' && (
            <Checkbox
              label="Can earn time with questions"
              checked={!!w.allowEarning}
              onChange={(e) => set({ allowEarning: e.currentTarget.checked })}
            />
          )}
          {w.mode === 'flexible' && (
            <Checkbox
              label="Use the time bank (save unused earned time; spend banked time when the limit runs out)"
              checked={!!w.allowBank}
              onChange={(e) => set({ allowBank: e.currentTarget.checked })}
            />
          )}
          {w.mode === 'no_access' && (
            <Switch
              label="Also lock the status bar and Quick Settings (needs full control)"
              checked={!!w.lockStatusBar}
              onChange={(e) => set({ lockStatusBar: e.currentTarget.checked })}
            />
          )}
        </Group>
      </Stack>
    </Card>
  );
}

function ScheduleCard({ initial }: { initial: Schedule }) {
  const qc = useQueryClient();
  const children = useChildren().data?.items ?? [];
  const [s, setS] = useState(initial);
  const [busy, setBusy] = useState(false);
  const windows = s.windows ?? [];
  const setWindows = (ws: Window[]) => setS({ ...s, windows: ws });

  async function save() {
    setBusy(true);
    try {
      const body = {
        name: s.name,
        childIds: s.childIds,
        priority: s.priority,
        enabled: s.enabled,
        windows,
      };
      setS(
        await unwrap(
          api.PUT('/api/v1/schedules/{id}', {
            params: { path: { id: s.id } },
            body,
          }),
        ),
      );
      await qc.invalidateQueries({ queryKey: ['schedules'] });
      notifications.show({
        message: 'Schedule saved. Tablets get it within seconds if connected.',
        color: 'green',
      });
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!confirm(`Delete the schedule "${s.name}"?`)) return;
    try {
      await unwrap(
        api.DELETE('/api/v1/schedules/{id}', {
          params: { path: { id: s.id } },
        }),
      );
      await qc.invalidateQueries({ queryKey: ['schedules'] });
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Card withBorder>
      <Stack>
        <Group align="flex-end">
          <TextInput label="Schedule name" value={s.name} onChange={(e) => setS({ ...s, name: e.currentTarget.value })} style={{ flex: 1 }} />
          <NumberInput
            label="Priority"
            description="Higher wins on overlap"
            value={s.priority}
            onChange={(v) => setS({ ...s, priority: Number(v) || 0 })}
            w={130}
          />
          <Switch label="On" checked={s.enabled} onChange={(e) => setS({ ...s, enabled: e.currentTarget.checked })} mb={8} />
        </Group>
        <MultiSelect
          label="Applies to"
          description="Each child keeps their own time; the schedule's windows are shared."
          data={children.map((c) => ({ value: c.id, label: c.name }))}
          value={s.childIds ?? []}
          onChange={(v) => setS({ ...s, childIds: v })}
          renderOption={({ option }) => <ChildBadge childId={option.value} />}
          error={(s.childIds ?? []).length === 0 ? 'Choose at least one child' : undefined}
        />
        {windows.length === 0 && (
          <Text size="sm" c="dimmed">
            No windows. Outside every window apps are blocked, so add at least one.
          </Text>
        )}
        {windows.map((w, i) => (
          <WindowRow
            key={i}
            w={w}
            onChange={(nw) => setWindows(windows.map((x, j) => (j === i ? nw : x)))}
            onRemove={() => setWindows(windows.filter((_, j) => j !== i))}
          />
        ))}
        <Group justify="space-between">
          <Button variant="default" size="xs" leftSection={<IconPlus size={14} />} onClick={() => setWindows([...windows, newWindow()])}>
            Add window
          </Button>
          <Group>
            <Button variant="subtle" color="red" size="xs" onClick={remove}>
              Delete schedule
            </Button>
            <Button size="xs" onClick={save} loading={busy}>
              Save schedule
            </Button>
          </Group>
        </Group>
      </Stack>
    </Card>
  );
}

/** A child's schedules (childId given) or every schedule, each with its windows and children. */
export function ScheduleEditor({ childId }: { childId?: string }) {
  const qc = useQueryClient();
  const one = useSchedules(childId ?? null);
  const all = useAllSchedules();
  const children = useChildren().data?.items ?? [];
  const data = childId ? one.data : all.data;

  async function add() {
    const body = {
      name: 'School days',
      childIds: childId ? [childId] : children.map((c) => c.id),
      windows: [
        newWindow(),
        {
          days: 0b1100000,
          start: '08:00',
          end: '20:00',
          mode: 'fixed' as const,
          limitMinutes: 120,
          scope: 'device' as const,
        },
      ],
    };
    try {
      await unwrap(api.POST('/api/v1/schedules', { body }));
      await qc.invalidateQueries({ queryKey: ['schedules'] });
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Stack>
      <Text size="sm">
        Apps can be used only inside a window. Times follow the tablet's time zone. Apps allowed for a child or everyone are never blocked or counted.
        A schedule can apply to several children; each child's time is counted separately.
      </Text>
      {(data?.items ?? []).map((s) => (
        <ScheduleCard key={s.id} initial={s} />
      ))}
      <Button variant="light" leftSection={<IconPlus size={16} />} onClick={add} w="fit-content" disabled={!childId && children.length === 0}>
        Add schedule
      </Button>
    </Stack>
  );
}

/** Every schedule, for the Children page's Schedules tab. */
export const AllSchedules = () => <ScheduleEditor />;
