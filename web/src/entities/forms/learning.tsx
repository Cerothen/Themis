import { Group, Stack, Text, Badge, NumberInput, Select, SimpleGrid } from '@mantine/core';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../../api/client';
import { KtFieldset } from '../../kit/KtFieldset';
import type { FormProps } from '../define';
import { useOptions } from '../rest';
import { GameSettings } from './gameSettings';
import { LinkRows, useBind, type Row } from './ui';

const rowsOf = (d: FormProps['d'], k: string) => (d[k] as Row[] | null) ?? [];
const gradeName = (n: unknown) => (n === -1 ? 'JK' : n === 0 ? 'SK' : String(n));

export function GameForm(p: FormProps) {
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

export function GameGroupForm(p: FormProps) {
  const { t } = useTranslation();
  const games = useOptions('/games');
  return (
    <KtFieldset legend={t('f.games')}>
      <LinkRows ro={p.ro} field="gameId" options={games} rows={rowsOf(p.d, 'games')} onChange={(r) => p.set('games', r.map((x) => ({ gameId: x.gameId })))} />
    </KtFieldset>
  );
}

export function EarningForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const games = useOptions('/games');
  const groups = useOptions('/game-groups');
  const combined = [...games.map((o) => ({ ...o, value: 'g:' + o.value })), ...groups.map((o) => ({ ...o, value: 'gg:' + o.value }))];
  const items = rowsOf(p.d, 'items');
  const ref = (r: Row) => (r.gameId ? 'g:' + r.gameId : 'gg:' + r.gameGroupId);
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {b.num('secondsPerCorrect', t('f.secondsPerCorrect'), { min: 15, max: 3600, step: 15 })}
        {b.num('maxMinutesPerWindow', t('f.maxMinutes'), { min: 1, max: 600 })}
        {b.num('skips', t('f.skips'), { min: 0, max: 50 })}
        {b.num('skipWindowMinutes', t('f.skipWindow'), { min: 1, max: 1440 })}
        {b.num('minSeconds', t('f.minSeconds'), { min: 0, max: 120 })}
        <Select label={t('f.multiplierPct')} disabled={p.ro} allowDeselect={false} value={String(p.d.timeMultiplierPct ?? 100)} data={['25', '50', '100', '200']} onChange={(v) => p.set('timeMultiplierPct', Number(v))} />
      </SimpleGrid>
      {b.bool('bankable', t('f.bankable'))}
      {b.bool('arcadeToLearning', t('f.arcadeToLearning'))}
      <KtFieldset legend={t('f.mix')}>
        <LinkRows
          ro={p.ro}
          field="ref"
          options={combined}
          rows={items.map((r) => ({ ...r, ref: ref(r) }))}
          onChange={(r) => p.set('items', r.map((x) => ({ ...(String(x.ref).startsWith('gg:') ? { gameGroupId: String(x.ref).slice(3) } : { gameId: String(x.ref).slice(2) }), weight: Number(x.weight ?? 1), gradeOffset: Number(x.gradeOffset ?? 0) })))}
        />
        {items.map((r, i) => (
          <Group key={i} gap="xs">
            <Text size="xs" w={24}>#{i + 1}</Text>
            <NumberInput size="xs" label={t('f.weight')} min={1} max={10} value={Number(r.weight ?? 1)} disabled={p.ro} w={90} onChange={(v) => p.set('items', items.map((x, j) => (j === i ? { ...x, weight: Number(v) || 1 } : x)))} />
            <NumberInput size="xs" label={t('f.levelShift')} min={-2} max={2} value={Number(r.gradeOffset ?? 0)} disabled={p.ro} w={90} onChange={(v) => p.set('items', items.map((x, j) => (j === i ? { ...x, gradeOffset: Number(v) || 0 } : x)))} />
          </Group>
        ))}
      </KtFieldset>
    </Stack>
  );
}
