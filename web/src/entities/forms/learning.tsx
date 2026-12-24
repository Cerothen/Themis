import { Group, Stack, Text, Badge, NumberInput, Select, SimpleGrid } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../../api/client';
import { info } from '../../help/help';
import type { FormTab } from '../../kit/KtFormState';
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

/** Games and groups with how often each comes up and how much easier or harder it is. */
function Mix(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const g = useGameRefs();
  const items = rowsOf(p.d, 'items');
  return (
    <Stack gap="xs">
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {b.num('repeatPenaltyPct', t('f.repeatPenalty'), { min: 0, max: 90, step: 10 })}
        {b.num('repeatForgetAfter', t('f.repeatForget'), { min: 1, max: 100 })}
      </SimpleGrid>
      <Text size="xs" c="dimmed">{t('f.mixHint')}</Text>
      <LinkRows
        sorted
        ro={p.ro}
        field="ref"
        kind="game-group"
        kindOf={g.kindOf}
        made={g.made}
        options={g.options}
        rows={items.map((r) => ({ ...r, ref: g.ref(r) }))}
        at={(_, i) => `items[${i}]`}
        onChange={(r) => p.set('items', r.map((x) => ({ ...g.item(x.ref), weight: Number(x.weight ?? 1), gradeOffset: Number(x.gradeOffset ?? 0) })))}
        extra={(r, set) => (
          <>
            <NumberInput size="xs" w={112} prefix={`${t('f.weight')} `} aria-label={t('f.weight')} title={t('f.weightHint')} min={1} max={10} clampBehavior="strict" allowDecimal={false} allowNegative={false} value={Number(r.weight ?? 1)} disabled={p.ro} onChange={(v) => set('weight', Number(v) || 1)} />
            <Select size="xs" w={132} aria-label={t('f.levelShift')} title={t('f.levelShiftHint')} allowDeselect={false} disabled={p.ro} value={String(r.gradeOffset ?? 0)} onChange={(v) => set('gradeOffset', Number(v))}
              data={[-2, -1, 0, 1, 2].map((n) => ({ value: String(n), label: n === 0 ? t('f.levelSame') : `${t('f.level')} ${n > 0 ? '+' : '−'}${Math.abs(n)}` }))} />
          </>
        )}
      />
    </Stack>
  );
}
