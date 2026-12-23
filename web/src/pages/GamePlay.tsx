import { Alert, Button, Group, Loader, Modal, Select, Stack, Table, Text, TextInput } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { game as GameEntity } from '../entities';
import { GameSettings } from '../entities/forms/gameSettings';
import { useList, type Ent } from '../entities/rest';
import { HelpTitle, info } from '../help/help';
import { gameHelp, WINDOW_HELP } from '../help/topics';
import { downloadGame } from '../lib/download';
import { useFormat } from '../lib/format';
import { GameViewer, type GameConfig } from './GameViewer';

type Version = Schemas['GamesVersion'];
type Session = Schemas['GamesSession'];
type Game = Schemas['GamesGame'];

/** Every stored game, those the server brings and uploaded ones. */
export const useGamePackages = () => useQuery({ queryKey: ['custom-games'], queryFn: () => unwrap(api.GET('/api/v1/custom-games')) });

/** The permissions of one version with their keys: a host is decided about on its own. */
export const asks = (v: Version) => (v.manifest.permissions ?? []).flatMap((p) =>
  p.name === 'internet' ? (p.hosts ?? []).map((h) => ({ key: `internet:${h}`, name: p.name, host: h, reason: p.reason })) : [{ key: p.name as string, name: p.name, host: '', reason: p.reason }]);
export const isAllowed = (g: Game, key: string) => g.allowed?.[key] ?? ['speak', 'vibrate', 'keepAwake'].includes(key);
/** What is asked for and allowed, as devices get it. */
export const granted = (g: Game | undefined, v: Version | undefined) => (g && v ? [...new Set(asks(v).filter((a) => isAllowed(g, a.key)).map((a) => a.name as string))] : []);

/** The language a game shows its texts in here: ours when it has it, else its first. */
const spokenIn = (v: Version, ours: string) => (v.manifest.supportedLocales?.includes(ours) ? ours : v.manifest.supportedLocales?.[0]);

const randomSeed = () => crypto.getRandomValues(new BigUint64Array(1))[0].toString();
/** Plays one version with a chosen grade, seed and settings; nothing is saved. */
function Try({ v, chosen, permissions }: { v: Version; chosen: Record<string, unknown>; permissions: string[] }) {
  const { t, i18n } = useTranslation();
  const [grade, setGrade] = useState(v.manifest.supportedGrades?.[0] ?? '');
  const [seed, setSeed] = useState(randomSeed);
  const [start, setStart] = useState(0);
  const schema = v.manifest.settingsSchema ?? [];
  const [values, setValues] = useState(chosen);
  const settings = Object.fromEntries(schema.map((f) => [f.key, values[f.key] ?? f.defaultValue]));
  const config: GameConfig = { seed, grade, settings, replayMode: false, replayState: null };
  return (
    <Stack>
      <Group align="flex-start" className="kt-row">
        <Select label={t('f.grade')} data={v.manifest.supportedGrades ?? []} value={grade} allowDeselect={false} onChange={(g) => g && setGrade(g)} w={100} />
        <TextInput {...info('seed', t('cg.seed'))} value={seed} onChange={(e) => setSeed(e.currentTarget.value.replace(/\D/g, '').slice(0, 20))} />
        <Button variant="default" onClick={() => setSeed(randomSeed())}>{t('cg.newSeed')}</Button>
        <Button variant="default" onClick={() => setStart((n) => n + 1)}>{t('cg.reset')}</Button>
      </Group>
      <GameViewer key={start} gameId={v.gameId} version={v.version} config={config} permissions={permissions} lang={spokenIn(v, i18n.language)} />
      {schema.length > 0 && <GameSettings schema={schema} values={values} onChange={setValues} />}
    </Stack>
  );
}

/** Tries the active version of the game behind an entry in the list of games. */
export function TryModal({ entry, version, onClose }: { entry?: Ent; version?: Version; onClose: () => void }) {
  const { t } = useTranslation();
  const packages = useGamePackages();
  const game = packages.data?.find((g) => (version ? g.id === version.gameId : g.key === entry?.key));
  const v = version ?? game?.versions?.[0];
  return (
    <Modal opened={!!entry || !!version} onClose={onClose} title={<HelpTitle to={gameHelp(game?.key ?? entry?.key) || WINDOW_HELP.tryGame}>{entry?.name ?? (v ? `${v.manifest.name} ${v.version}` : '')}</HelpTitle>} size="xl" zIndex={600}>
      {game && v ? <Try v={v} permissions={granted(game, v)} chosen={(entry?.settings as Record<string, unknown> | undefined) ?? {}} /> : packages.isLoading ? <Loader size="sm" /> : <Text>{t('cg.missing')}</Text>}
    </Modal>
  );
}

/** What a game reported about a round: texts it chose itself, or nothing. */
export function reported(s: Session): { state: unknown; prompt?: string; answer?: string; given?: string } {
  try {
    const state = JSON.parse(s.replayStateJson) as unknown;
    const o = (state && typeof state === 'object' ? state : {}) as Record<string, unknown>;
    const text = (k: string) => (typeof o[k] === 'string' ? o[k] : undefined);
    return { state, prompt: text('prompt'), answer: text('answer'), given: text('given') };
  } catch {
    return { state: s.replayStateJson };
  }
}

/**
 * A played round exactly as the child had it: the same version, seed, grade and settings. When that
 * version was deleted, the active one stands in for it and the window says so.
 */
export function ReplayModal({ round, onClose }: { round: Session | null; onClose: () => void }) {
  const { t, i18n } = useTranslation();
  const fmt = useFormat();
  const packages = useGamePackages();
  const listed = useList<Ent>('/games').data;
  const game = packages.data?.find((g) => g.id === round?.gameId);
  const played = game?.versions?.find((v) => v.version === round?.version);
  const version = played ?? game?.versions?.[0];
  const said = round ? reported(round) : undefined;
  const facts = round && said ? ([['cg.task', said.prompt], ['cg.given', said.given], ['cg.answer', said.answer], ['f.grade', round.grade], ['cg.seed', round.seed], ['ops.version', round.version], ['f.when', fmt.dateTime(round.playedAt)]] as const).filter(([, v]) => v) : [];
  return (
    <Modal opened={!!round} onClose={onClose} title={<HelpTitle to={gameHelp(game?.key) || WINDOW_HELP.replay}>{listed?.find((g) => g.key === game?.key)?.name ?? game?.name ?? ''}</HelpTitle>} size="xl">
      {round && said && (
        <Stack>
          <Table variant="vertical" layout="fixed"><Table.Tbody>{facts.map(([k, v]) => <Table.Tr key={k}><Table.Th w={130}>{t(k)}</Table.Th><Table.Td>{v}</Table.Td></Table.Tr>)}</Table.Tbody></Table>
          {version && !played && <Alert color="yellow" variant="light">{t('cg.otherVersion', { version: version.version })}</Alert>}
          {version && version.manifest.replay !== 'EXACT' && <Alert variant="light">{t(version.manifest.replay === 'START' ? 'cg.sameStart' : 'cg.noReplay')}</Alert>}
          {version ? version.manifest.replay !== 'NONE' && <GameViewer gameId={round.gameId} version={round.version} permissions={granted(game, version)} lang={spokenIn(version, i18n.language)} config={{ seed: round.seed, grade: round.grade, settings: round.settings ?? {}, replayMode: true, replayState: said.state }} />
            : packages.isLoading ? <Loader size="sm" /> : <Text>{t('cg.missing')}</Text>}
        </Stack>
      )}
    </Modal>
  );
}

/** Learning > Games: every game can be played right here. */
export function GamesTab() {
  const { t } = useTranslation();
  const packages = useGamePackages();
  const [trying, setTrying] = useState<Ent | null>(null);
  return (
    <>
      <GameEntity.Tab actions={[{ label: t('cg.try'), button: true, onClick: setTrying }, { label: t('cg.download'), onClick: (r) => { const v = packages.data?.find((g) => g.key === r.key)?.versions?.[0]; if (v) downloadGame(v); } }]} />
      <TryModal entry={trying ?? undefined} onClose={() => setTrying(null)} />
    </>
  );
}

/** "Try" in the footer of a game's window, with the settings as they are now. */
export function GameFooter({ id, d }: { id: string; d: Record<string, unknown> }) {
  const { t } = useTranslation();
  const [on, setOn] = useState(false);
  return (
    <>
      <Button variant="light" onClick={() => setOn(true)}>{t('cg.try')}</Button>
      <TryModal entry={on ? ({ ...d, id, name: String(d.name ?? '') } as Ent) : undefined} onClose={() => setOn(false)} />
    </>
  );
}
