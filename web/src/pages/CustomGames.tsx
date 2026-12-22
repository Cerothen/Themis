import { Alert, Badge, Button, FileButton, Group, Modal, Select, Stack, Switch, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { GameSettings } from '../entities/forms/gameSettings';
import { useList, useOptions, type Ent } from '../entities/rest';
import { useEditor } from '../kit/KtEditorStack';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { useFormat } from '../lib/format';
import { GameViewer, type GameConfig } from './GameViewer';

type Version = Schemas['GamesVersion'];
type Session = Schemas['GamesSession'];
type Game = Schemas['GamesGame'];

/** The permissions of one version with their keys: a host is decided about on its own. */
const asks = (v: Version) => (v.manifest.permissions ?? []).flatMap((p) =>
  p.name === 'internet' ? (p.hosts ?? []).map((h) => ({ key: `internet:${h}`, name: p.name, host: h, reason: p.reason })) : [{ key: p.name as string, name: p.name, host: '', reason: p.reason }]);
const isAllowed = (g: Game, key: string) => g.allowed?.[key] ?? ['speak', 'vibrate', 'keepAwake'].includes(key);
/** What is asked for and allowed, as devices get it. */
const granted = (g: Game | undefined, v: Version | undefined) => (g && v ? [...new Set(asks(v).filter((a) => isAllowed(g, a.key)).map((a) => a.name as string))] : []);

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

const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
const randomSeed = () => crypto.getRandomValues(new BigUint64Array(1))[0].toString();
/** Plays one version with a chosen grade, seed and settings; nothing is saved. */
function Try({ v, chosen, permissions }: { v: Version; chosen: Record<string, unknown>; permissions: string[] }) {
  const { t } = useTranslation();
  const [grade, setGrade] = useState(v.manifest.supportedGrades?.[0] ?? '');
  const [seed, setSeed] = useState(randomSeed);
  const schema = v.manifest.settingsSchema ?? [];
  const [values, setValues] = useState(chosen);
  const settings = Object.fromEntries(schema.map((f) => [f.key, values[f.key] ?? f.defaultValue]));
  const config: GameConfig = { seed, grade, settings, replayMode: false, replayState: null };
  return (
    <Stack>
      <Group align="flex-end">
        <Select label={t('f.grade')} data={v.manifest.supportedGrades ?? []} value={grade} allowDeselect={false} onChange={(g) => g && setGrade(g)} w={100} />
        <TextInput label={t('cg.seed')} value={seed} onChange={(e) => setSeed(e.currentTarget.value.replace(/\D/g, '').slice(0, 20))} />
        <Button variant="default" onClick={() => setSeed(randomSeed())}>{t('cg.newSeed')}</Button>
      </Group>
      <GameViewer gameId={v.gameId} version={v.version} config={config} permissions={permissions} />
      {schema.length > 0 && <GameSettings schema={schema} values={values} onChange={setValues} />}
    </Stack>
  );
}

function replayState(s: Session): unknown {
  try {
    return JSON.parse(s.replayStateJson);
  } catch {
    return s.replayStateJson;
  }
}

/** Learning > Custom games: packages, and what children played, which can be replayed. */
export function CustomGames() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const children = useOptions('/children');
  // The package's entry in the game lists holds its name, colour and chosen settings.
  const listed = useList<Ent>('/games').data;
  const entity = (gameId: string) => listed?.find((g) => g.key === `custom:${gameId}`);
  const ed = useEditor();
  const games = useQuery({ queryKey: ['custom-games'], queryFn: () => unwrap(api.GET('/api/v1/custom-games')) });
  const sessions = useQuery({ queryKey: ['custom-game-sessions'], queryFn: () => unwrap(api.GET('/api/v1/custom-games/sessions', { params: { query: { limit: 100 } } })) });
  const [trying, setTrying] = useState<Version | null>(null);
  const [deciding, setDeciding] = useState<Version | null>(null);
  const [replay, setReplay] = useState<Session | null>(null);
  // Games made from packages also appear in the game lists.
  const reload = () => void qc.invalidateQueries();
  const upload = useMutation({
    mutationFn: (f: File) => unwrap(api.POST('/api/v1/custom-games', { body: f as unknown as string, bodySerializer: (b) => b as unknown as File, headers: { 'Content-Type': 'application/x-tar' } })),
    // A game that asks for something, or has something odd in it, shows that right away.
    onSuccess: (v) => { reload(); notifications.show({ message: t('common.saved'), color: 'green' }); if (asks(v).length || v.manifest.notes?.length) setDeciding(v); },
    onError: failed,
  });
  const remove = async (v: Version) => {
    if (!(await confirm({ title: t('cg.delete'), body: `${v.manifest.name} ${v.version}`, confirmLabel: t('common.delete'), danger: true }))) return;
    await unwrap(api.DELETE('/api/v1/custom-games/{id}/versions/{version}', { params: { path: { id: v.gameId, version: v.version } } })).then(reload, failed);
  };
  const versions = (games.data ?? []).flatMap((g) => g.versions ?? []);
  const childName = (id: string) => children.find((c) => c.value === id)?.label ?? '–';
  const gameName = (id: string) => games.data?.find((g) => g.id === id)?.name ?? id;
  const game = (id: string) => games.data?.find((g) => g.id === id);
  const versionOf = (s: Session) => versions.find((v) => v.gameId === s.gameId && v.version === s.version);
  const newest = (v: Version) => game(v.gameId)?.versions?.[0]?.version === v.version;
  return (
    <Stack>
      <Group justify="space-between">
        <Text size="sm" c="dimmed" style={{ flex: 1 }}>{t('cg.hint')}</Text>
        <FileButton accept=".tar,.zip" onChange={(f) => f && upload.mutate(f)}>{(p) => <Button {...p} loading={upload.isPending}>{t('cg.upload')}</Button>}</FileButton>
      </Group>
      <KtDataTable
        rows={versions}
        id={(v) => `${v.gameId}@${v.version}`}
        loading={games.isLoading}
        columns={[
          { key: 'name', title: t('f.name'), card: 'title', filter: 'text', value: (v) => v.manifest.name },
          { key: 'version', title: t('ops.version'), card: 'kv', value: (v) => v.version },
          { key: 'grades', title: t('f.grades'), card: 'kv', value: (v) => (v.manifest.supportedGrades ?? []).join(', ') },
          { key: 'size', title: t('ops.size'), card: 'kv', value: (v) => v.size, render: (v) => fmt.number(v.size) },
          { key: 'sessions', title: t('cg.sessions'), card: 'kv', value: (v) => v.sessions },
          { key: 'permissions', title: t('cg.perm.title'), card: 'badge', value: (v) => granted(game(v.gameId), v).length,
            render: (v) => newest(v) && (game(v.gameId)?.undecided ?? []).length > 0 ? <Badge color="yellow">{t('cg.perm.waiting')}</Badge> : <Text size="sm">{t('cg.perm.count', { on: granted(game(v.gameId), v).length, all: new Set(asks(v).map((a) => a.name)).size })}</Text> },
          { key: 'uploadedAt', title: t('f.when'), card: 'kv', value: (v) => v.uploadedAt, render: (v) => fmt.dateTime(v.uploadedAt) },
        ]}
        actions={[{ label: t('cg.settings'), hidden: (v) => !entity(v.gameId), onClick: (v) => ed.open('game', entity(v.gameId)!.id) }, { label: t('cg.perm.title'), hidden: (v) => !newest(v), onClick: setDeciding }, { label: t('cg.try'), onClick: setTrying }, { label: t('common.delete'), color: 'red', onClick: (v) => void remove(v) }]}
      />
      <KtFieldset legend={t('cg.sessions')}>
        <KtDataTable
          rows={sessions.data ?? []}
          id={(s) => s.id}
          loading={sessions.isLoading}
          columns={[
            { key: 'game', title: t('f.name'), card: 'title', filter: 'select', value: (s) => gameName(s.gameId) },
            { key: 'child', title: t('f.defaultChildLabel'), card: 'kv', filter: 'select', value: (s) => childName(s.childId) },
            { key: 'playedAt', title: t('f.when'), card: 'kv', value: (s) => s.playedAt, render: (s) => fmt.dateTime(s.playedAt) },
            { key: 'grade', title: t('f.grade'), card: 'kv', value: (s) => s.grade },
            { key: 'passed', title: t('cg.result'), card: 'badge', filter: 'select', value: (s) => t(s.passed ? 'cg.passed' : 'cg.notPassed') },
            { key: 'awarded', title: t('f.earning'), card: 'kv', value: (s) => s.awardedSeconds ?? 0, render: (s) => fmt.duration(s.awardedSeconds ?? 0) },
          ]}
          onOpen={setReplay}
          openLabel={t('cg.replay')}
        />
      </KtFieldset>
      <Modal opened={!!deciding && !!game(deciding.gameId)} onClose={() => setDeciding(null)} title={deciding ? t('cg.perm.of', { name: deciding.manifest.name }) : ''}>
        {deciding && game(deciding.gameId) && <Permissions key={deciding.gameId + deciding.version} game={game(deciding.gameId)!} version={deciding} onClose={() => setDeciding(null)} />}
      </Modal>
      <Modal opened={!!trying} onClose={() => setTrying(null)} title={trying ? `${trying.manifest.name} ${trying.version}` : ''} size="xl">{trying && <Try v={trying} permissions={granted(game(trying.gameId), trying)} chosen={(entity(trying.gameId)?.settings as Record<string, unknown> | undefined) ?? {}} />}</Modal>
      <Modal opened={!!replay} onClose={() => setReplay(null)} title={replay ? `${gameName(replay.gameId)} ${replay.version}` : ''} size="xl">
        {replay && <GameViewer gameId={replay.gameId} version={replay.version} permissions={granted(game(replay.gameId), versionOf(replay))} inexact={versionOf(replay)?.manifest.replay !== 'EXACT'} config={{ seed: replay.seed, grade: replay.grade, settings: replay.settings ?? {}, replayMode: true, replayState: replayState(replay) }} />}
      </Modal>
    </Stack>
  );
}
