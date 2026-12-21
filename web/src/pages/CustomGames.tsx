import { Button, FileButton, Group, Modal, Select, Stack, Text, TextInput } from '@mantine/core';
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

const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
const randomSeed = () => crypto.getRandomValues(new BigUint64Array(1))[0].toString();
/** Plays one version with a chosen grade, seed and settings; nothing is saved. */
function Try({ v, chosen }: { v: Version; chosen: Record<string, unknown> }) {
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
      <GameViewer gameId={v.gameId} version={v.version} config={config} />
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
  const [replay, setReplay] = useState<Session | null>(null);
  // Games made from packages also appear in the game lists.
  const reload = () => void qc.invalidateQueries();
  const upload = useMutation({
    mutationFn: (f: File) => unwrap(api.POST('/api/v1/custom-games', { body: f as unknown as string, bodySerializer: (b) => b as unknown as File, headers: { 'Content-Type': 'application/x-tar' } })),
    onSuccess: () => { reload(); notifications.show({ message: t('common.saved'), color: 'green' }); },
    onError: failed,
  });
  const remove = async (v: Version) => {
    if (!(await confirm({ title: t('cg.delete'), body: `${v.manifest.name} ${v.version}`, confirmLabel: t('common.delete'), danger: true }))) return;
    await unwrap(api.DELETE('/api/v1/custom-games/{id}/versions/{version}', { params: { path: { id: v.gameId, version: v.version } } })).then(reload, failed);
  };
  const versions = (games.data ?? []).flatMap((g) => g.versions ?? []);
  const childName = (id: string) => children.find((c) => c.value === id)?.label ?? '–';
  const gameName = (id: string) => games.data?.find((g) => g.id === id)?.name ?? id;
  const exact = (s: Session) => versions.find((v) => v.gameId === s.gameId && v.version === s.version)?.manifest.seedContract?.seedMode === 'FULL_DETERMINISTIC';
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
          { key: 'uploadedAt', title: t('f.when'), card: 'kv', value: (v) => v.uploadedAt, render: (v) => fmt.dateTime(v.uploadedAt) },
        ]}
        actions={[{ label: t('cg.settings'), hidden: (v) => !entity(v.gameId), onClick: (v) => ed.open('game', entity(v.gameId)!.id) }, { label: t('cg.try'), onClick: setTrying }, { label: t('common.delete'), color: 'red', onClick: (v) => void remove(v) }]}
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
      <Modal opened={!!trying} onClose={() => setTrying(null)} title={trying ? `${trying.manifest.name} ${trying.version}` : ''} size="xl">{trying && <Try v={trying} chosen={(entity(trying.gameId)?.settings as Record<string, unknown> | undefined) ?? {}} />}</Modal>
      <Modal opened={!!replay} onClose={() => setReplay(null)} title={replay ? `${gameName(replay.gameId)} ${replay.version}` : ''} size="xl">
        {replay && <GameViewer gameId={replay.gameId} version={replay.version} inexact={!exact(replay)} config={{ seed: replay.seed, grade: replay.grade, settings: replay.settings ?? {}, replayMode: true, replayState: replayState(replay) }} />}
      </Modal>
    </Stack>
  );
}
