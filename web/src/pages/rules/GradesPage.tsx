import { Badge, Button, Checkbox, Group, NumberInput, Popover, SegmentedControl, Stack, Table, Text, Tooltip, UnstyledButton } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useMe } from '../../api/hooks';
import { fail } from './shared';
import { TYPES } from './EarningEditor';

type Cell = Schemas['GameGrade'];
const GRADES = ['JK', 'SK', '1', '2', '3', '4', '5', '6', '7', '8'] as const;
const key = (c: { type: string; grade: string }) => `${c.type}/${c.grade}`;
const isDefault = (c: Cell) => c.enabled && c.weight === 1 && c.levelShift === 0;

/** One cell: a tick for on/off, and a popover for weight and level. */
function GradeCell({ cell, onChange, readOnly }: { cell: Cell; onChange: (c: Cell) => void; readOnly: boolean }) {
  return (
    <Group gap={4} wrap="nowrap" justify="center">
      <Checkbox
        size="xs"
        checked={cell.enabled}
        disabled={readOnly}
        onChange={(e) => onChange({ ...cell, enabled: e.currentTarget.checked })}
        aria-label="On"
      />
      <Popover width={240} position="bottom" withArrow shadow="md" disabled={readOnly || !cell.enabled}>
        <Popover.Target>
          <UnstyledButton aria-label="Weight and level" style={{ minWidth: 34, textAlign: 'center' }}>
            {cell.enabled ? (
              <Group gap={2} wrap="nowrap" justify="center">
                {cell.weight !== 1 && (
                  <Badge size="xs" variant="light">
                    ×{cell.weight}
                  </Badge>
                )}
                {cell.levelShift !== 0 && (
                  <Badge size="xs" variant="light" color={cell.levelShift < 0 ? 'teal' : 'orange'}>
                    {cell.levelShift > 0 ? `+${cell.levelShift}` : cell.levelShift}
                  </Badge>
                )}
                {isDefault(cell) && (
                  <Text size="xs" c="dimmed">
                    ⋯
                  </Text>
                )}
              </Group>
            ) : (
              <Text size="xs" c="dimmed">
                off
              </Text>
            )}
          </UnstyledButton>
        </Popover.Target>
        <Popover.Dropdown>
          <Stack gap="xs">
            <NumberInput
              label="Weight"
              description="How often, compared with the other games"
              min={1}
              max={10}
              size="xs"
              value={cell.weight}
              onChange={(v) => onChange({ ...cell, weight: Math.min(10, Math.max(1, Number(v) || 1)) })}
            />
            <Text size="xs" fw={500}>
              Level
            </Text>
            <SegmentedControl
              size="xs"
              fullWidth
              value={String(cell.levelShift)}
              onChange={(v) => onChange({ ...cell, levelShift: Number(v) })}
              data={[
                { value: '-2', label: '−2' },
                { value: '-1', label: '−1' },
                { value: '0', label: 'Grade' },
                { value: '1', label: '+1' },
                { value: '2', label: '+2' },
              ]}
            />
            <Text size="xs" c="dimmed">
              Plays this game as if the child were this many grades lower or higher.
            </Text>
          </Stack>
        </Popover.Dropdown>
      </Popover>
    </Group>
  );
}

/**
 * Earning games per grade: turn each game on or off for a grade, weight it, and play it at an
 * easier or harder level. Applies to every child in that grade, on top of each child's own mix.
 */
export function GradesPage() {
  const qc = useQueryClient();
  const admin = useMe().data?.role === 'admin';
  const { data } = useQuery({ queryKey: ['game-grades'], queryFn: () => unwrap(api.GET('/api/v1/game-grades')) });
  const [edits, setEdits] = useState<Record<string, Cell>>({});
  const [busy, setBusy] = useState(false);
  useEffect(() => setEdits({}), [data]);
  const cells = useMemo(() => {
    const m: Record<string, Cell> = {};
    for (const c of data?.items ?? []) m[key(c)] = c;
    return { ...m, ...edits };
  }, [data, edits]);
  const changed = Object.keys(edits).length;
  const rows = useMemo(() => {
    const builtIn = TYPES.map((t) => ({ type: t.type as string, label: t.label, hint: t.hint, custom: false }));
    const custom: typeof builtIn = [];
    for (const c of data?.items ?? []) {
      if (c.source === 'custom' && !custom.some((r) => r.type === c.type)) {
        custom.push({
          type: c.type,
          label: c.label || c.type.replace(/^custom:/, ''),
          hint: 'An uploaded custom game (Children › Custom games)',
          custom: true,
        });
      }
    }
    return [...builtIn, ...custom];
  }, [data]);

  async function save() {
    setBusy(true);
    try {
      const items = Object.values(edits).map(({ type, grade, enabled, weight, levelShift }) => ({ type, grade, enabled, weight, levelShift }));
      await unwrap(api.PUT('/api/v1/game-grades', { body: { items } }));
      await qc.invalidateQueries({ queryKey: ['game-grades'] });
      notifications.show({ color: 'green', message: 'Saved. Tablets get it at their next sync.' });
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  function setRow(type: string, on: boolean) {
    const next = { ...edits };
    for (const g of GRADES) {
      const c = cells[`${type}/${g}`];
      if (c && c.supported !== false) next[key(c)] = { ...c, enabled: on };
    }
    setEdits(next);
  }

  if (!data) return null;
  return (
    <Stack>
      <Text size="sm" c="dimmed">
        For every child in a grade. A game turned off here is never asked in that grade, even if the child's own question mix includes it. The weight
        multiplies the child's weight; the level plays the game as an easier or harder grade. Grade comes from each child's profile.
      </Text>
      <Table.ScrollContainer minWidth={900}>
        <Table striped withColumnBorders verticalSpacing={4} horizontalSpacing={4}>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Game</Table.Th>
              {GRADES.map((g) => (
                <Table.Th key={g} style={{ textAlign: 'center' }}>
                  {g}
                </Table.Th>
              ))}
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {rows.map((t) => (
              <Table.Tr key={t.type}>
                <Table.Td>
                  <Group gap={6} wrap="nowrap">
                    <Tooltip label={t.hint} multiline w={320}>
                      <Text size="sm">{t.label}</Text>
                    </Tooltip>
                    <Badge size="xs" variant="light" color={t.custom ? 'grape' : 'gray'}>
                      {t.custom ? 'Custom' : 'Built-in'}
                    </Badge>
                  </Group>
                  {admin && (
                    <Group gap={4}>
                      <Button size="compact-xs" variant="subtle" onClick={() => setRow(t.type, true)}>
                        All on
                      </Button>
                      <Button size="compact-xs" variant="subtle" color="gray" onClick={() => setRow(t.type, false)}>
                        All off
                      </Button>
                    </Group>
                  )}
                </Table.Td>
                {GRADES.map((g) => {
                  const c = cells[`${t.type}/${g}`];
                  return (
                    <Table.Td key={g} style={{ background: c && key(c) in edits ? 'var(--mantine-color-yellow-light)' : undefined }}>
                      {c &&
                        (c.supported === false ? (
                          <Tooltip label="The game's package doesn't support this grade">
                            <Text size="xs" c="dimmed" ta="center">
                              —
                            </Text>
                          </Tooltip>
                        ) : (
                          <GradeCell cell={c} readOnly={!admin} onChange={(n) => setEdits({ ...edits, [key(n)]: n })} />
                        ))}
                    </Table.Td>
                  );
                })}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      </Table.ScrollContainer>
      {admin && (
        <Group justify="flex-end">
          <Button variant="default" disabled={!changed} onClick={() => setEdits({})}>
            Discard
          </Button>
          <Button onClick={save} loading={busy} disabled={!changed}>
            Save {changed ? `${changed} change${changed === 1 ? '' : 's'}` : ''}
          </Button>
        </Group>
      )}
    </Stack>
  );
}
