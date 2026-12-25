import { Alert, Badge, Button, FileButton, Group, Image, Modal, Stack, Switch, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useList, type Ent } from '../entities/rest';
import { HelpTitle, Info } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { useEditor } from '../kit/KtEditorStack';
import { KtDataTable } from '../kit/KtDataTable';
import { downloadGame, saveText } from '../lib/download';
import { useFormat } from '../lib/format';
import { asks, granted, isAllowed, TryModal, useGamePackages } from './GamePlay';
import { isLast, useVersions } from './GameVersions';

type Version = Schemas['GamesVersion'];
type Game = Schemas['GamesGame'];

/** The one document a person or an AI assistant needs to make a game. */
const saveSpec = async () => saveText('game-packages-3.0.md', (await import('../../../docs/spec/game-packages.md?raw')).default);

/** A parent decides what a game may do beyond a web page. */
function Permissions({ game, version, onClose }: { game: Game; version: Version; onClose: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const list = asks(version);
  const [on, setOn] = useState<Record<string, boolean>>(() => Object.fromEntries(list.map((a) => [a.key, isAllowed(game, a.key)])));
  const save = useMutation({
    mutationFn: () => unwrap(api.PUT('/api/v1/custom-games/{id}/permissions', { params: { path: { id: game.id } }, body: { allowed: on } })),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['custom-games'] }); onClose(); },
    onError: failed,
  });
  return (
    <Stack>
      <Text size="sm" c="dimmed">{list.length ? t('cg.perm.hint') : t('cg.perm.none')}</Text>
      {version.manifest.minChrome > 0 && <Text size="sm" c="dimmed">{t('cg.minChrome', { version: version.manifest.minChrome })}</Text>}
      {list.map((a) => (
        <Switch
          key={a.key}
          checked={on[a.key]}
          onChange={(e) => { const c = e.currentTarget.checked; setOn((o) => ({ ...o, [a.key]: c })); }}
          label={a.host ? t('cg.perm.internet', { host: a.host }) : t(`cg.perm.${a.name}`)}
          description={a.reason ? `“${a.reason}”` : undefined}
        />
      ))}
      {(version.manifest.notes ?? []).length > 0 && (
        <Alert color="yellow" variant="light" title={t('cg.notes')}>{version.manifest.notes!.map((n) => <Text size="sm" key={n}>{n}</Text>)}</Alert>
      )}
      <Group justify="flex-end">
        <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
        {list.length > 0 && <Button loading={save.isPending} onClick={() => save.mutate()}>{t('common.save')}</Button>}
      </Group>
    </Stack>
  );
}

/** What children see where they pick a game. */
function Picture({ game, width }: { game: Game; width: number | string }) {
  const { t } = useTranslation();
  if (!game.preview) return <Text size="sm" c="dimmed">{t('cg.picture.none')}</Text>;
  return <Image src={`/api/v1/custom-games/${game.id}/preview?v=${game.preview}`} alt="" w={width} radius="sm" style={{ aspectRatio: '4 / 3' }} />;
}

/** A parent's own picture for a game, for one that brings none or a better one. */
function PictureEditor({ game }: { game: Game }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const done = { onSuccess: () => qc.invalidateQueries({ queryKey: ['custom-games'] }), onError: failed };
  const params = { path: { id: game.id } };
  const upload = useMutation({
    mutationFn: (f: File) => unwrap(api.PUT('/api/v1/custom-games/{id}/preview', { params, body: f as unknown as string, bodySerializer: (b) => b as unknown as File, headers: { 'Content-Type': 'application/octet-stream' } })),
    ...done,
  });
  const reset = useMutation({ mutationFn: () => unwrap(api.DELETE('/api/v1/custom-games/{id}/preview', { params })), ...done });
  const packed = !!game.versions?.find((v) => v.active)?.manifest.preview;
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('cg.picture.hint')}</Text>
      <Picture game={game} width="100%" />
      <Group justify="flex-end">
        {game.previewOwn && <Button variant="default" loading={reset.isPending} onClick={() => reset.mutate()}>{t(packed ? 'cg.picture.reset' : 'cg.picture.remove')}</Button>}
        <FileButton accept="image/png,image/jpeg,image/webp" onChange={(f) => f && upload.mutate(f)}>{(p) => <Button {...p} loading={upload.isPending}>{t('cg.picture.upload')}</Button>}</FileButton>
      </Group>
    </Stack>
  );
}

const GRADES = ['JK', 'SK', 'G1', 'G2', 'G3', 'G4', 'G5', 'G6', 'G7', 'G8'];
/** Neighbouring grades as a span: JK–G3. */
const gradeSpan = (list: string[]) => {
  const at = list.map((g) => GRADES.indexOf(g)).sort((a, b) => a - b);
  return list.length > 2 && at[at.length - 1] - at[0] === list.length - 1 ? `${GRADES[at[0]]}–${GRADES[at[at.length - 1]]}` : list.join(', ');
};

const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
/** Learning > Custom games: uploaded packages and what they may do. */
export function CustomGames() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const qc = useQueryClient();
  // The package's entry in the game lists holds its name, colour and chosen settings.
  const listed = useList<Ent>('/games').data;
  const ed = useEditor();
  const games = useGamePackages();
  const entity = (gameId: string) => listed?.find((g) => g.key === game(gameId)?.key);
  const { use, remove } = useVersions();
  const [trying, setTrying] = useState<Version | null>(null);
  const [picturing, setPicturing] = useState<Version | null>(null);
  const [deciding, setDeciding] = useState<Version | null>(null);
  // Games made from packages also appear in the game lists.
  const reload = () => void qc.invalidateQueries();
  const upload = useMutation({
    mutationFn: (f: File) => unwrap(api.POST('/api/v1/custom-games', { body: f as unknown as string, bodySerializer: (b) => b as unknown as File, headers: { 'Content-Type': 'application/octet-stream' } })),
    // A game that asks for something, or has something odd in it, shows that right away.
    onSuccess: (v) => { reload(); notifications.show({ message: t('common.saved'), color: 'green' }); if (asks(v).length || v.manifest.notes?.length) setDeciding(v); },
    onError: failed,
  });
  const versions = (games.data ?? []).filter((g) => g.versions?.some((v) => !v.own)).flatMap((g) => g.versions ?? []);
  const game = (id: string) => games.data?.find((g) => g.id === id);
  return (
    <Stack>
      <Group justify="space-between">
        <Group gap={6}>
          <Button variant="default" onClick={() => void saveSpec()}>{t('cg.spec')}</Button>
          <Info text={t('cg.hint')} />
        </Group>
        <FileButton onChange={(f) => f && upload.mutate(f)}>{(p) => <Button {...p} loading={upload.isPending}>{t('cg.upload')}</Button>}</FileButton>
      </Group>
      <KtDataTable
        rows={versions}
        id={(v) => `${v.gameId}@${v.version}`}
        loading={games.isLoading}
        columns={[
          { key: 'name', title: t('f.name'), card: 'title', filter: 'text', value: (v) => v.manifest.name },
          { key: 'picture', title: t('cg.picture.title'), card: 'kv', value: (v) => (game(v.gameId)?.preview ? 1 : 0), render: (v) => (v.active ? <Picture game={game(v.gameId)!} width={64} /> : null) },
          { key: 'version', title: t('ops.version'), card: 'kv', value: (v) => v.version },
          { key: 'active', title: t('cg.active'), card: 'badge', filter: 'select', value: (v) => (v.active ? t('cg.active') : ''), render: (v) => <Group gap={4}>{v.active && <Badge color="green">{t('cg.active')}</Badge>}{v.own && <Badge variant="light">{t(v.shipped ? 'cg.own' : 'cg.ownEarlier')}</Badge>}</Group> },
          { key: 'grades', title: t('f.grades'), card: 'kv', value: (v) => gradeSpan(v.manifest.supportedGrades ?? []) },
          { key: 'ecma', title: t('cg.needs'), card: 'kv', value: (v) => v.manifest.ecmaVersion, render: (v) => <Text size="sm" title={t('cg.minChrome', { version: v.manifest.minChrome || '64' })}>{`ES${v.manifest.ecmaVersion}`}</Text> },
          { key: 'size', title: t('ops.size'), card: 'kv', value: (v) => v.size, render: (v) => fmt.number(v.size) },
          { key: 'sessions', title: t('cg.sessions'), card: 'kv', value: (v) => v.sessions },
          { key: 'permissions', title: t('cg.perm.title'), card: 'badge', value: (v) => granted(game(v.gameId), v).length,
            render: (v) => v.active && (game(v.gameId)?.undecided ?? []).length > 0 ? <Badge color="yellow">{t('cg.perm.waiting')}</Badge> : <Text size="sm">{t('cg.perm.count', { on: granted(game(v.gameId), v).length, all: new Set(asks(v).map((a) => a.name)).size })}</Text> },
          { key: 'uploadedAt', title: t('f.when'), card: 'kv', value: (v) => v.uploadedAt, render: (v) => fmt.dateTime(v.uploadedAt) },
        ]}
        actions={[{ label: t('cg.try'), button: true, onClick: setTrying }, { label: t('cg.use'), button: true, hidden: (v) => v.active, onClick: (v) => use.mutate(v) }, { label: t('cg.settings'), hidden: (v) => !entity(v.gameId), onClick: (v) => ed.open('game', entity(v.gameId)!.id) }, { label: t('cg.picture.title'), hidden: (v) => !v.active, onClick: setPicturing }, { label: t('cg.perm.title'), hidden: (v) => !v.active, onClick: setDeciding }, { label: t('cg.download'), onClick: downloadGame }, { label: t('common.delete'), color: 'red', hidden: (v) => v.shipped || isLast(game(v.gameId), v), onClick: (v) => void remove(v) }]}
      />
      <Modal opened={!!deciding && !!game(deciding.gameId)} onClose={() => setDeciding(null)} title={<HelpTitle to={WINDOW_HELP.gamePermissions}>{deciding ? t('cg.perm.of', { name: deciding.manifest.name }) : ''}</HelpTitle>}>
        {deciding && game(deciding.gameId) && <Permissions key={deciding.gameId + deciding.version} game={game(deciding.gameId)!} version={deciding} onClose={() => setDeciding(null)} />}
      </Modal>
      <Modal opened={!!picturing && !!game(picturing.gameId)} onClose={() => setPicturing(null)} title={<HelpTitle to={WINDOW_HELP.gamePicture}>{picturing ? t('cg.picture.of', { name: picturing.manifest.name }) : ''}</HelpTitle>}>
        {picturing && game(picturing.gameId) && <PictureEditor game={game(picturing.gameId)!} />}
      </Modal>
      <TryModal version={trying ?? undefined} entry={trying ? entity(trying.gameId) : undefined} onClose={() => setTrying(null)} />
    </Stack>
  );
}
