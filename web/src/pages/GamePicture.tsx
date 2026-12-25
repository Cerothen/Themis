import { Button, FileButton, Group, Image, Input, Skeleton, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useGamePackages } from './GamePlay';

type Game = Schemas['GamesGame'];

/** What children see where they pick a game. */
export function GamePicture({ game, width }: { game: Game; width: number }) {
  const { t } = useTranslation();
  if (!game.preview) return <Text size="sm" c="dimmed">{t('cg.picture.none')}</Text>;
  return <Image src={`/api/v1/custom-games/${game.id}/preview?v=${game.preview}`} alt="" w={width} maw="100%" radius="sm" style={{ aspectRatio: '4 / 3' }} />;
}

/** The picture of any game, built-in or uploaded, and a parent's own in its place. It is kept at once, without Save. */
export function GamePictureField({ gameKey, ro }: { gameKey: string; ro: boolean }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const packages = useGamePackages();
  const game = packages.data?.find((g) => g.key === gameKey);
  const done = {
    onSuccess: () => qc.invalidateQueries({ queryKey: ['custom-games'] }),
    onError: (e: unknown) => { notifications.show({ message: errorText(e), color: 'red' }); },
  };
  const params = { path: { id: game?.id ?? '' } };
  const upload = useMutation({
    mutationFn: (f: File) => unwrap(api.PUT('/api/v1/custom-games/{id}/preview', { params, body: f as unknown as string, bodySerializer: (b) => b as unknown as File, headers: { 'Content-Type': 'application/octet-stream' } })),
    ...done,
  });
  const reset = useMutation({ mutationFn: () => unwrap(api.DELETE('/api/v1/custom-games/{id}/preview', { params })), ...done });
  if (packages.isPending) return <Skeleton h={180} w={240} />;
  if (!game) return null;
  const packed = !!game.versions?.find((v) => v.active)?.manifest.preview;
  return (
    <Input.Wrapper label={t('cg.picture.title')} description={t('cg.picture.hint')} labelElement="div">
      <Stack gap="xs" mt={6}>
        <GamePicture game={game} width={240} />
        {!ro && (
          <Group gap="xs">
            <FileButton accept="image/png,image/jpeg,image/webp" onChange={(f) => f && upload.mutate(f)}>{(p) => <Button {...p} size="xs" variant="default" loading={upload.isPending}>{t('cg.picture.upload')}</Button>}</FileButton>
            {game.previewOwn && <Button size="xs" variant="subtle" loading={reset.isPending} onClick={() => reset.mutate()}>{t(packed ? 'cg.picture.reset' : 'cg.picture.remove')}</Button>}
          </Group>
        )}
      </Stack>
    </Input.Wrapper>
  );
}
