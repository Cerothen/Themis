import { Badge, Button, Group, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { useConfirm } from '../kit/KtConfirm';
import { downloadGame } from '../lib/download';
import { useFormat } from '../lib/format';
import { TryModal, useGamePackages } from './GamePlay';

type Version = Schemas['GamesVersion'];

/** The only version left of a game with played rounds stays: nothing else could replay them. */
export const isLast = (game: Schemas['GamesGame'] | undefined, v: Version) => v.sessions > 0 && game?.versions?.length === 1;

/** Choosing and deleting stored versions of a game. */
export function useVersions() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const confirm = useConfirm();
  const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
  const reload = () => qc.invalidateQueries({ predicate: (q) => ['custom-games', '/games'].includes(String(q.queryKey[0])) });
  const use = useMutation({
    mutationFn: (v: Version) => unwrap(api.PUT('/api/v1/custom-games/{id}/active', { params: { path: { id: v.gameId } }, body: { version: v.version } })),
    onSuccess: (v) => { void reload(); notifications.show({ message: t('cg.nowActive', { version: v.version }), color: 'green' }); },
    onError: failed,
  });
  const remove = async (v: Version) => {
    const body = <>{v.manifest.name} {v.version}. {v.sessions > 0 ? t('cg.deletePlayed', { count: v.sessions }) : t('cg.deleteUnplayed')}</>;
    if (!(await confirm({ title: t('cg.delete'), body, confirmLabel: t('common.delete'), danger: true }))) return;
    await unwrap(api.DELETE('/api/v1/custom-games/{id}/versions/{version}', { params: { path: { id: v.gameId, version: v.version }, query: { played: v.sessions > 0 } } })).then(reload, failed);
  };
  return { use, remove };
}

/** Every stored version of one game: which one devices get, and the earlier ones to go back to. */
export function GameVersions({ gameKey, ro }: { gameKey: string; ro: boolean }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const { use, remove } = useVersions();
  const [trying, setTrying] = useState<Version | null>(null);
  const game = useGamePackages().data?.find((g) => g.key === gameKey);
  const edit = !ro && can('learning.edit');
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('cg.versionsHint')}</Text>
      {(game?.versions ?? []).map((v) => (
        <Group key={v.version} justify="space-between" p="xs" style={{ border: '1px solid var(--mantine-color-default-border)', borderRadius: 'var(--mantine-radius-sm)' }}>
          <div>
            <Group gap="xs">
              <Text fw={600}>{v.version}</Text>
              {v.active && <Badge color="green">{t('cg.active')}</Badge>}
              {v.own && <Badge variant="light">{t(v.shipped ? 'cg.own' : 'cg.ownEarlier')}</Badge>}
            </Group>
            <Text size="xs" c="dimmed">{fmt.dateTime(v.uploadedAt)} · {t('cg.played', { count: v.sessions })}</Text>
          </div>
          <Group gap="xs">
            {edit && !v.active && <Button size="xs" loading={use.isPending} onClick={() => use.mutate(v)}>{t('cg.use')}</Button>}
            <Button size="xs" variant="light" onClick={() => setTrying(v)}>{t('cg.try')}</Button>
            <Button size="xs" variant="default" onClick={() => downloadGame(v)}>{t('cg.download')}</Button>
            {edit && !v.shipped && <Button size="xs" variant="subtle" color="red" disabled={isLast(game, v)} title={isLast(game, v) ? t('cg.keptForReplay') : undefined} onClick={() => void remove(v)}>{t('common.delete')}</Button>}
          </Group>
        </Group>
      ))}
      <TryModal version={trying ?? undefined} onClose={() => setTrying(null)} />
    </Stack>
  );
}
