import { Group, Stack, Text, Badge, Select, SimpleGrid } from '@mantine/core';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../../api/client';
import { info } from '../../help/help';
import { KtDataTable, type KtColumn } from '../../kit/KtDataTable';
import type { FormTab } from '../../kit/KtFormState';
import { useFormat } from '../../lib/format';
import { GameVersions } from '../../pages/GameVersions';
import type { FormProps } from '../define';
import { useOptions, type Ent } from '../rest';
import { GameSettings } from './gameSettings';
import { LinkRows, useBind, type Row } from './ui';

const rowsOf = (d: FormProps['d'], k: string) => (d[k] as Row[] | null) ?? [];
const gradeName = (n: unknown) => (n === -1 ? 'JK' : n === 0 ? 'SK' : String(n));

export function useGameTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  return [
    { id: 'settings', label: t('cg.settings'), fields: ['freeSkips', 'settings'], content: () => <GameOptions {...p} /> },
    { id: 'versions', label: t('cg.versions'), content: () => <GameVersions gameKey={String(p.d.key)} ro={p.ro} /> },
  ];
}

function GameOptions(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  return (
    <Stack gap="xs">
      <Group gap="xs"><Text size="sm" c="dimmed">{t('f.category')}:</Text><Badge variant="light">{t(`game.${p.d.category}`)}</Badge></Group>
      <Text size="sm">{t('f.grades')}: {gradeName(p.d.gradeMin)} – {gradeName(p.d.gradeMax)}</Text>
      {b.bool('freeSkips', t('f.freeSkips'), t('f.freeSkipsHint'))}
      {p.d.type !== 'custom' && <Text size="xs" c="dimmed">{t('f.gameReadOnly')}</Text>}
      {p.d.type === 'custom' && <GameSettings schema={(p.d.settingsSchema as Schemas['GamesSettingField'][] | null) ?? []} values={(p.d.settings as Record<string, unknown> | null) ?? {}} onChange={(v) => p.set('settings', v)} ro={p.ro} />}
    </Stack>
  );
}

export function useGameGroupTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  const b = useBind(p);
  const hint = (g: Ent) => (g.arcade ? t('game.arcade') : '');
  const games = useOptions('/games', undefined, undefined, hint);
  const education = useOptions('/games', (g) => !g.arcade, undefined, hint);
  return [{
    id: 'games', label: t('f.games'), fields: ['autoAddEducation', 'autoAddArcade', 'games'],
    content: () => (
      <Stack>
        <Stack gap="xs">
          {b.check('autoAddEducation', t('f.autoAddEducation'))}
          {b.check('autoAddArcade', t('f.autoAddArcade'))}
          <Text size="xs" c="dimmed">{t('f.autoAddHint')}</Text>
        </Stack>
        <LinkRows sorted bulk={[{ label: t('links.addAll'), options: games }, { label: t('f.addEducation'), options: education }]} ro={p.ro} field="gameId" kind="game" options={games} rows={rowsOf(p.d, 'games')} onChange={(r) => p.set('games', r.map((x) => ({ gameId: x.gameId })))} />
      </Stack>
    ),
  }];
}

type GameRef = { gameId?: string; gameGroupId?: string };
/** Games and game groups in one list, told apart by a prefix. */
export function useGameRefs() {
  const { t } = useTranslation();
  const games = useOptions('/games');
  const groups = useOptions('/game-groups', undefined, undefined, () => t('e.gameGroup.one'));
  return {
    options: [...games.map((o) => ({ ...o, value: 'g:' + o.value })), ...groups.map((o) => ({ ...o, value: 'gg:' + o.value }))],
    ref: (r: Row) => (r.gameId ? `g:${String(r.gameId)}` : `gg:${String(r.gameGroupId)}`),
    item: (ref: unknown): GameRef => (String(ref).startsWith('gg:') ? { gameGroupId: String(ref).slice(3) } : { gameId: String(ref).slice(2) }),
    kindOf: (v: string): [string, string] => (v.startsWith('gg:') ? ['game-group', v.slice(3)] : ['game', v.slice(2)]),
    made: (id: string) => 'gg:' + id,
  };
}

export function useEarningTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  return [
    { id: 'rewards', label: t('f.rewards'), fields: ['secondsPerCorrect', 'maxMinutesPerWindow', 'skips', 'skipWindowMinutes', 'minSeconds', 'timeMultiplierPct', 'bankable', 'arcadeToLearning'], content: () => <Rewards {...p} /> },
    { id: 'mix', label: t('f.mix'), fields: ['repeatPenaltyPct', 'repeatForgetAfter', 'items'], content: () => <Mix {...p} /> },
    { id: 'preview', label: t('f.preview'), content: () => <MixPreview {...p} /> },
  ];
}

function Rewards(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {b.num('secondsPerCorrect', t('f.secondsPerCorrect'), { min: 15, max: 3600, step: 15 })}
        {b.num('maxMinutesPerWindow', t('f.maxMinutes'), { min: 1, max: 600 })}
        {b.num('skips', t('f.skips'), { min: 0, max: 50 })}
        {b.num('skipWindowMinutes', t('f.skipWindow'), { min: 1, max: 1440 })}
        {b.num('minSeconds', t('f.minSeconds'), { min: 0, max: 120 })}
        <Select {...info('timeMultiplierPct', t('f.multiplierPct'))} disabled={p.ro} allowDeselect={false} value={String(p.d.timeMultiplierPct ?? 100)} data={['25', '50', '100', '200']} onChange={(v) => p.set('timeMultiplierPct', Number(v))} />
      </SimpleGrid>
      {b.bool('bankable', t('f.bankable'))}
      {b.bool('arcadeToLearning', t('f.arcadeToLearning'))}
    </Stack>
  );
}

/** The three values an entry can set; one left unset comes from the next entry with the game. */
const MODIFIERS = ['weight', 'gradeOffset', 'timeMultiplierPct'] as const;
const TIMES = [25, 50, 75, 100, 125, 150, 200, 250, 300, 400, 500, 1000];

function useModifierText() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const short = {
    weight: (n: number) => String(n),
    gradeOffset: (n: number) => (n === 0 ? t('f.levelSame') : `${n > 0 ? '+' : '−'}${Math.abs(n)}`),
    timeMultiplierPct: (n: number) => `×${fmt.number(n / 100)}`,
  };
  const long = {
    weight: (n: number) => `${t('f.weight')} ${short.weight(n)}`,
    gradeOffset: (n: number) => (n === 0 ? short.gradeOffset(n) : `${t('f.level')} ${short.gradeOffset(n)}`),
    timeMultiplierPct: (n: number) => `${t('f.timeShort')} ${short.timeMultiplierPct(n)}`,
  };
  return { short, long };
}

/** The entries as the server takes them, in the order they are saved. */
const mixItems = (g: ReturnType<typeof useGameRefs>, rows: Row[]) =>
  rows.map((x) => ({ ...g.item(x.ref ?? g.ref(x)), ...Object.fromEntries(MODIFIERS.filter((k) => x[k] != null).map((k) => [k, Number(x[k])])) }));

/** Game groups in the order they decide, and single games, each with what they change. */
function Mix(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const g = useGameRefs();
  const text = useModifierText().long;
  const choices = { weight: Array.from({ length: 10 }, (_, i) => i + 1), gradeOffset: [-2, -1, 0, 1, 2], timeMultiplierPct: TIMES };
  const names = { weight: t('f.weight'), gradeOffset: t('f.level'), timeMultiplierPct: t('f.timeShort') };
  const hints = { weight: t('f.weightHint'), gradeOffset: t('f.levelShiftHint'), timeMultiplierPct: t('f.gameTimesHint') };
  const isGroup = (key: string) => key.startsWith('gg:');
  return (
    <Stack gap="xs">
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {b.num('repeatPenaltyPct', t('f.repeatPenalty'), { min: 0, max: 90, step: 10 })}
        {b.num('repeatForgetAfter', t('f.repeatForget'), { min: 1, max: 100 })}
      </SimpleGrid>
      <Text size="xs" c="dimmed">{t('f.mixHint')}</Text>
      <LinkRows
        sections={[
          { title: t('f.mixGroups'), hint: t('f.mixGroupsHint'), has: isGroup },
          { title: t('f.mixGames'), hint: t('f.mixGamesHint'), sorted: true, has: (key) => !isGroup(key) },
        ]}
        ro={p.ro}
        field="ref"
        kind="game-group"
        kindOf={g.kindOf}
        made={g.made}
        options={g.options}
        rows={rowsOf(p.d, 'items').map((r) => ({ ...r, ref: g.ref(r) }))}
        at={(_, i) => `items[${i}]`}
        onChange={(r) => p.set('items', mixItems(g, r))}
        extra={(r, set) => MODIFIERS.map((k) => {
          const now = r[k] == null ? undefined : Number(r[k]);
          const all = now === undefined || choices[k].includes(now) ? choices[k] : [...choices[k], now].sort((x, y) => x - y);
          return (
            <Select key={k} size="xs" w={112} rightSectionWidth={16} styles={{ input: { paddingInlineStart: 6, paddingInlineEnd: 14 } }} aria-label={names[k]} title={hints[k]} allowDeselect={false} disabled={p.ro} value={String(now ?? 'unset')} onChange={(v) => set(k, v === 'unset' ? undefined : Number(v))}
              data={[{ value: 'unset', label: t('f.notSet', { what: names[k] }) }, ...all.map((n) => ({ value: String(n), label: text[k](n) }))]} />
          );
        })}
      />
    </Stack>
  );
}

type MixGame = Schemas['PolicyMixGame'];
type Modifier = Schemas['PolicyModifier'];

/** Every game of the list, also before it is saved, with the values that apply and where they come from. */
function MixPreview(p: FormProps) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const g = useGameRefs();
  const text = useModifierText().short;
  const groups = useOptions('/game-groups');
  const [grade, setGrade] = useState('');
  const items = mixItems(g, rowsOf(p.d, 'items'));
  const q = useQuery({
    queryKey: ['/earnings', 'mix', items],
    queryFn: () => unwrap(api.POST('/api/v1/earnings/mix', { body: { items: items as Schemas['EarningItem'][] } })),
    placeholderData: keepPreviousData,
  });
  const games = q.data ?? [];
  const level = (x: MixGame) => Math.min(8, Math.max(-1, Number(grade) + x.gradeOffset.value));
  const out = (x: MixGame) => {
    if (x.arcade && !p.d.arcadeToLearning) return t('f.outArcade');
    return grade !== '' && (level(x) < x.gradeMin || level(x) > x.gradeMax) ? t('f.outGrade') : '';
  };
  const total = games.reduce((n, x) => n + (out(x) ? 0 : x.weight.value), 0);
  const share = (x: MixGame) => (out(x) ? 0 : (x.weight.value * 100) / total);
  const seconds = (x: MixGame) => Math.floor((Number(p.d.secondsPerCorrect ?? 0) * Number(p.d.timeMultiplierPct ?? 100) * x.timeMultiplierPct.value) / 10000);
  const clock = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
  const from = (m: Modifier) => (m.source === 'game' ? t('f.fromGame') : m.source === 'group' ? groups.find((o) => o.value === m.gameGroupId)?.label ?? '…' : t('f.fromNone'));
  const modifier = (k: (typeof MODIFIERS)[number], title: string): KtColumn<MixGame> => ({
    key: k, title, card: 'kv', value: (x) => x[k].value,
    render: (x) => <><Text size="sm">{text[k](x[k].value)}</Text><Text size="xs" c="dimmed">{from(x[k])}</Text></>,
  });
  const columns: KtColumn<MixGame>[] = [
    { key: 'name', title: t('f.name'), card: 'title', filter: 'text', value: (x) => x.name },
    modifier('weight', t('f.weight')),
    modifier('gradeOffset', t('f.level')),
    modifier('timeMultiplierPct', t('f.timeShort')),
    { key: 'worth', title: t('f.worth'), card: 'kv', value: seconds, render: (x) => clock(seconds(x)) },
    { key: 'share', title: t('f.comesUp'), card: 'kv', value: share, render: (x) => out(x) ? <Text size="xs" c="dimmed">{out(x)}</Text> : `${fmt.number(Math.round(share(x) * 10) / 10)} %` },
    { key: 'grades', title: t('f.grades'), card: 'kv', value: (x) => x.gradeMin, render: (x) => `${gradeName(x.gradeMin)} – ${gradeName(x.gradeMax)}` },
  ];
  return (
    <Stack gap="xs">
      <Text size="sm" c="dimmed">{t('f.previewHint')}</Text>
      {items.length === 0 && <Text size="sm">{t('f.previewEmpty')}</Text>}
      <Select w={220} label={t('f.previewGrade')} value={grade} allowDeselect={false} onChange={(v) => setGrade(v ?? '')}
        data={[{ value: '', label: t('f.anyGrade') }, ...Array.from({ length: 10 }, (_, i) => ({ value: String(i - 1), label: gradeName(i - 1) }))]} />
      {q.isError && <Text size="sm" c="red">{t('f.previewFailed')}</Text>}
      {!q.isPending && games.length > 0 && total === 0 && <Text size="sm" c="orange">{t('f.previewNothing')}</Text>}
      <KtDataTable rows={games} columns={columns} id={(x) => x.key} loading={q.isPending} empty={t('f.previewNothing')} />
    </Stack>
  );
}
