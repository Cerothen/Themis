import { Alert, Badge, Button, Checkbox, Group, NumberInput, SegmentedControl, Slider, Stack, Switch, Table, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { fail } from './shared';

type Earning = Schemas['Earning'];
type QType = Schemas['QuestionWeight']['type'];

export const TYPES: { type: QType; label: string; hint: string }[] = [
  { type: 'arithmetic', label: 'Arithmetic', hint: 'Add, subtract, multiply, divide' },
  { type: 'missing_number', label: 'Missing numbers', hint: '? + 4 = 9, then equations from grade 5' },
  { type: 'patterns', label: 'Number patterns', hint: '3, 7, 11, ?' },
  { type: 'fractions', label: 'Compare', hint: 'Bigger or smaller: whole numbers, then fractions from grade 2' },
  { type: 'word_problems', label: 'Word problems', hint: 'Short stories with numbers' },
  { type: 'spelling', label: 'Spelling', hint: 'Pick the right spelling of a word read aloud (Canadian spelling)' },
  { type: 'measurement', label: 'Measurement', hint: 'Time, money, units, then conversions and change' },
  { type: 'shapes', label: 'Shapes', hint: 'Sides and corners, then perimeter, area and volume' },
  { type: 'matching', label: 'Matching', hint: 'Connect four pairs: number words, sums and products, fractions and decimals' },
  { type: 'word_search', label: 'Word search', hint: 'Find grade words in a letter grid; diagonals from grade 3, backwards from 6' },
  {
    type: 'balance',
    label: 'Scale balancer',
    hint: 'Drag a number weight to balance ? + 3 = 8 (JK to 1) up to 7 × ? − 4 = 31 with negatives (7 to 8)',
  },
  {
    type: 'coding',
    label: 'Bot Router (coding)',
    hint: 'Drag Forward, Turn and Repeat blocks to drive a robot to a battery; bigger grids and a block limit in later grades',
  },
  {
    type: 'money',
    label: 'Market & Vault (money)',
    hint: 'Drag Canadian coins and bills into a vault to make an amount or give change; fewest pieces in grades 7 and 8',
  },
  {
    type: 'symmetry',
    label: 'Laser Mirror (symmetry)',
    hint: 'Tap squares to mirror a glowing pattern across a laser line; diagonal lines from grade 4, two lines in 7 and 8',
  },
  {
    type: 'word_forge',
    label: 'Word Forge (spelling)',
    hint: 'Hear a word and drag letter tiles into the slots; extra decoy letters from grade 1',
  },
  {
    type: 'rotation',
    label: 'Matrix Lock (turns and flips)',
    hint: 'Turn and flip a pattern to match the lock in few moves; flips only in JK to 1, all moves and a 4×4 grid in 7 and 8',
  },
  {
    type: 'map_grid',
    label: 'Map Pin (grids and coordinates)',
    hint: 'Drop a pin on a map square like B3 (JK to 3), a point (x, y) from grade 4, all four quadrants from grade 6',
  },
  {
    type: 'cannon',
    label: 'Cannon & Hoop (set, launch, watch)',
    hint: 'Pick a power (and from grade 3 an angle), launch, and watch the ball fly; number line to grade 2, walls from 3, wind from 6, coordinates in 7 and 8',
  },
  {
    type: 'potion',
    label: 'Potion & Beaker Lab (fractions, volume, ratios)',
    hint: 'Plan pours and fill a flask to the line: halves in JK, mL in 3, fractions in 4, decimals in 5, ratios in 6, percent in 7, mixed units in 8',
  },
  {
    type: 'timing',
    label: 'Traffic Timing (beats, multiples, d = rt)',
    hint: 'Pick when the car leaves so every light is green: beats in JK, skip counting in 1 and 2, clock times in 3, light cycles in 4 and 5, distance and speed from 6',
  },
  {
    type: 'logic',
    label: 'Seal & Lion Podiums (logic clues)',
    hint: 'Line up circus performers to fit every clue: small to big in JK, first and last in SK, left of and next to later, between and not next to from 5',
  },
  {
    type: 'bolts',
    label: 'Scaffold Bolts (position and transformations)',
    hint: 'Put bolts where the clues say: above or below the star in JK and SK, steps in 1 to 3, coordinates in 4 to 6, reflections, translations and rotations in 7 and 8',
  },
  {
    type: 'sentences',
    label: 'Sentence Track Switcher (grammar)',
    hint: 'Flip track switches so the train builds a right sentence: sounds in JK, punctuation in 1, tenses in 2, homophones in 3, conjunctions in 5, voice in 6, semicolons in 7',
  },
  {
    type: 'lab',
    label: 'Habitat & Force Lab (science)',
    hint: 'Set up an experiment and run it: sink or float in JK to 1, friction in 2 and 3, circuits in 4 and 6, levers in 5 and 7, mechanical advantage in 8',
  },
  {
    type: 'tracing',
    label: 'Glyph & Cursive Tracer (handwriting)',
    hint: 'Trace lines in JK, capitals in SK, print in 1, cursive letters in 2, cursive words from 3',
  },
  {
    type: 'data_bars',
    label: 'Data Bars (graphs)',
    hint: 'Drag bar heights to match a table: pictures in JK and SK, counting by 2s in 3, 5s in 4, 10s in 5; set a bar for a given mean from 5 and median in 7 and 8',
  },
  {
    type: 'food_chain',
    label: 'Food Chain (science)',
    hint: 'Put living things in order from plant to top eater: 2 links in JK and SK, 3 in 1 to 3, 4 in 4 and 5, 5 with producer and consumer names from 6; decoys from other habitats',
  },
  {
    type: 'circuit',
    label: 'Circuit Builder (science)',
    hint: 'Turn wire tiles to close the loop from battery to bulb: 3x3 in JK and SK, 4x4 in 1 and 2, 5x5 with spare wires in 3 to 5, 6x6 with two bulbs from 6',
  },
  {
    type: 'tangram',
    label: 'Tangram (spatial)',
    hint: 'Drag and turn pieces to fill a shape: 2 pieces in JK, 3 in SK, 4 with outlines in 1 and 2, 5 in 3 and 4, all 7 from 5',
  },
];

/**
 * How a child earns minutes by answering questions in flexible windows that allow earning.
 * Without childId: the settings for every child without their own.
 */
export function EarningEditor({ childId, grade }: { childId?: string; grade?: string }) {
  const [e, setE] = useState<Earning | null>(null);
  const [saving, setSaving] = useState(false);
  const customs = useQuery({ queryKey: ['custom-games'], queryFn: () => unwrap(api.GET('/api/v1/custom-games')) }).data?.items ?? [];
  const rows = [
    ...TYPES.map((t) => ({ ...t, custom: false })),
    // Arcade games never earn time, so they are not in the mix.
    ...customs
      .filter((g) => !g.versions?.[0]?.manifest.curriculumStrands?.includes('ARCADE_REWARD'))
      .map((g) => ({ type: 'custom:' + g.id, label: g.name || g.id, hint: 'Uploaded custom game (Children › Custom games)', custom: true })),
  ];
  useEffect(() => {
    setE(null);
    unwrap(childId ? api.GET('/api/v1/children/{id}/earning', { params: { path: { id: childId } } }) : api.GET('/api/v1/everyone/earning'))
      .then(setE)
      .catch(fail);
  }, [childId]);
  if (!e) return null;

  const set = (patch: Partial<Earning>) => setE({ ...e, ...patch });
  const weight = (t: QType) => (e.questionTypes ?? []).find((q) => q.type === t)?.weight ?? 0;
  const setWeight = (t: QType, w: number) =>
    set({ questionTypes: [...(e.questionTypes ?? []).filter((q) => q.type !== t), ...(w > 0 ? [{ type: t, weight: w }] : [])] });

  async function save() {
    setSaving(true);
    try {
      const { $schema: _, inherited: __, ...body } = e!;
      setE(
        await unwrap(
          childId
            ? api.PUT('/api/v1/children/{id}/earning', { params: { path: { id: childId } }, body })
            : api.PUT('/api/v1/everyone/earning', { body }),
        ),
      );
      notifications.show({ color: 'green', message: 'Earning settings saved. Tablets pick them up right away.' });
    } catch (err) {
      fail(err);
    } finally {
      setSaving(false);
    }
  }

  async function useEveryones() {
    try {
      setE(await unwrap(api.DELETE('/api/v1/children/{id}/earning', { params: { path: { id: childId! } } })));
      notifications.show({ color: 'green', message: "Back to everyone's earning settings." });
    } catch (err) {
      fail(err);
    }
  }

  return (
    <Stack>
      {childId && (
        <Alert variant="light" color={e.inherited ? 'blue' : 'gray'} p="xs">
          <Group justify="space-between">
            <Text size="sm">
              {e.inherited
                ? "Using everyone's settings (Everyone › Earning). Saving here gives this child their own."
                : "This child has their own settings instead of everyone's."}
            </Text>
            {!e.inherited && (
              <Button size="compact-sm" variant="default" onClick={useEveryones}>
                Use everyone's
              </Button>
            )}
          </Group>
        </Alert>
      )}
      <Text size="sm">
        In a flexible window with earning turned on, the child can open "Earn time" on the tablet and answer questions. Questions match the child's
        grade{grade ? ` (${grade})` : ''}, which you set in Manage › Profile.
      </Text>
      <Group grow align="flex-start">
        <NumberInput
          label="Minutes per correct answer"
          description="In quarter minutes: 0.25 is 15 seconds"
          min={0.25}
          max={60}
          step={0.25}
          decimalScale={2}
          value={e.minutesPerCorrect}
          onChange={(v) => set({ minutesPerCorrect: Math.max(0.25, Math.round((Number(v) || 0.25) * 4) / 4) })}
        />
        <NumberInput
          label="Most minutes per window"
          min={1}
          max={600}
          value={e.maxMinutesPerBlock}
          onChange={(v) => set({ maxMinutesPerBlock: Number(v) || 1 })}
        />
      </Group>
      <Group grow align="flex-start">
        <NumberInput label="Skips allowed" min={0} max={50} value={e.skipsPerWindow} onChange={(v) => set({ skipsPerWindow: Number(v) || 0 })} />
        <NumberInput
          label="…per this many minutes"
          min={1}
          max={1440}
          value={e.skipWindowMinutes}
          onChange={(v) => set({ skipWindowMinutes: Number(v) || 1 })}
        />
        <NumberInput
          label="Seconds before an answer counts"
          description="Stops tapping through"
          min={0}
          max={120}
          value={e.minSecondsPerQuestion}
          onChange={(v) => set({ minSecondsPerQuestion: Number(v) || 0 })}
        />
      </Group>
      <Switch
        label="Save unused earned minutes for later"
        description="Only in windows that allow the bank"
        checked={e.bankable}
        onChange={(ev) => set({ bankable: ev.currentTarget.checked })}
      />
      <Stack gap={4}>
        <Text fw={500} size="sm">
          Read-aloud button
        </Text>
        <Text size="xs" c="dimmed">
          On games that are not about reading, such as word problems. By grade: on for JK to grade 2, off for 3 to 8.
        </Text>
        <SegmentedControl
          w="fit-content"
          value={e.readAloud == null ? 'grade' : e.readAloud ? 'on' : 'off'}
          onChange={(v) => set({ readAloud: v === 'grade' ? undefined : v === 'on' })}
          data={[
            { value: 'grade', label: 'By grade' },
            { value: 'on', label: 'On' },
            { value: 'off', label: 'Off' },
          ]}
        />
      </Stack>
      <Text fw={500} size="sm">
        Question mix
      </Text>
      <Table verticalSpacing={6}>
        <Table.Tbody>
          {rows.map((t) => (
            <Table.Tr key={t.type}>
              <Table.Td w={36}>
                <Checkbox checked={weight(t.type) > 0} onChange={(ev) => setWeight(t.type, ev.currentTarget.checked ? 1 : 0)} aria-label={t.label} />
              </Table.Td>
              <Table.Td>
                <Group gap={6}>
                  <Text size="sm">{t.label}</Text>
                  <Badge size="xs" variant="light" color={t.custom ? 'grape' : 'gray'}>
                    {t.custom ? 'Custom' : 'Built-in'}
                  </Badge>
                </Group>
                <Text size="xs" c="dimmed">
                  {t.hint}
                </Text>
              </Table.Td>
              <Table.Td w={180}>
                {weight(t.type) > 0 && (
                  <Slider
                    min={1}
                    max={5}
                    step={1}
                    value={Math.min(weight(t.type), 5)}
                    onChange={(v) => setWeight(t.type, v)}
                    label={(v) => `×${v}`}
                    aria-label={`${t.label} weight`}
                  />
                )}
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
      <Button onClick={save} loading={saving} disabled={!e.questionTypes?.length} w="fit-content">
        Save
      </Button>
    </Stack>
  );
}
