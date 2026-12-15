import { Badge, Button, FileButton, Group, Modal, Select, Stack, Switch, Table, Text, TextInput, Tooltip } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../../api/client';
import { useChildren, useMe } from '../../api/hooks';
import { DynamicGameSettingsForm, withDefaults, type GameSettings } from '../../components/DynamicGameSettingsForm';
import { SandboxedReplayViewer, type ReplayConfig } from '../../components/SandboxedReplayViewer';
import { fail } from './shared';

type Game = Schemas['Game'];
type Version = Schemas['Version'];
type ChildGame = Schemas['ChildGame'];
type Session = Schemas['Session'];

const useGames = () => useQuery({ queryKey: ['custom-games'], queryFn: () => unwrap(api.GET('/api/v1/custom-games')) });
const kb = (n: number) => (n >= 1 << 20 ? `${(n / (1 << 20)).toFixed(1)} MB` : `${Math.ceil(n / 1024)} KB`);
const randomSeed = () => {
  const a = new Uint32Array(2);
  crypto.getRandomValues(a);
  return ((BigInt(a[0]) << 32n) | BigInt(a[1])).toString();
};

/** Plays one version in the sandboxed viewer with a chosen grade, seed and settings. */
function TryModal({ v, onClose }: { v: Version | null; onClose: () => void }) {
  const [grade, setGrade] = useState('');
  const [seed, setSeed] = useState(randomSeed);
  const [settings, setSettings] = useState<GameSettings>({});
  const [locale, setLocale] = useState('en');
  const [a11y, setA11y] = useState({ reducedMotion: false, colorblindMode: false, highContrast: false });
  const [run, setRun] = useState<ReplayConfig | null>(null);
  useEffect(() => {
    if (!v) return;
    setGrade(v.manifest.supportedGrades?.[0] ?? '');
    setSettings(withDefaults(v.manifest.settingsSchema ?? [], null));
    setLocale(v.manifest.supportedLocales?.[0] ?? 'en');
    setRun(null);
  }, [v]);
  if (!v) return null;
  return (
    <Modal opened onClose={onClose} title={`${v.manifest.name} ${v.version}`} size="xl">
      <Stack>
        <Group align="end">
          <Select
            label="Grade"
            data={v.manifest.supportedGrades ?? []}
            value={grade}
            onChange={(g) => g && setGrade(g)}
            allowDeselect={false}
            w={100}
          />
          <TextInput label="Seed" value={seed} onChange={(e) => setSeed(e.currentTarget.value.replace(/\D/g, '').slice(0, 20))} w={220} />
          <Button variant="default" onClick={() => setSeed(randomSeed())}>
            New seed
          </Button>
          {(v.manifest.supportedLocales ?? []).length > 1 && (
            <Select
              label="Language"
              data={v.manifest.supportedLocales ?? []}
              value={locale}
              onChange={(l) => l && setLocale(l)}
              allowDeselect={false}
              w={100}
            />
          )}
          <Button onClick={() => setRun({ seed, grade, settings, replayMode: false, replayState: null, locale, accessibilityPrefs: a11y })}>
            Play
          </Button>
        </Group>
        {v.manifest.specVersion?.startsWith('2.') && (
          <Group gap="md">
            <Switch
              size="xs"
              label="Reduced motion"
              checked={a11y.reducedMotion}
              onChange={(e) => setA11y({ ...a11y, reducedMotion: e.currentTarget.checked })}
            />
            <Switch
              size="xs"
              label="Colourblind mode"
              checked={a11y.colorblindMode}
              onChange={(e) => setA11y({ ...a11y, colorblindMode: e.currentTarget.checked })}
            />
            <Switch
              size="xs"
              label="High contrast"
              checked={a11y.highContrast}
              onChange={(e) => setA11y({ ...a11y, highContrast: e.currentTarget.checked })}
            />
          </Group>
        )}
        <DynamicGameSettingsForm schema={v.manifest.settingsSchema ?? []} value={settings} onChange={setSettings} />
        {run && <SandboxedReplayViewer gameId={v.gameId} version={v.version} config={run} />}
      </Stack>
    </Modal>
  );
}

/** Upload packages, see versions, delete unused ones, try a version. */
export function CustomGamePackages() {
  const qc = useQueryClient();
  const admin = useMe().data?.role === 'admin';
  const { data } = useGames();
  const [busy, setBusy] = useState(false);
  const [trying, setTrying] = useState<Version | null>(null);

  async function upload(file: File | null) {
    if (!file) return;
    setBusy(true);
    try {
      const v = await unwrap(
        api.POST('/api/v1/custom-games', {
          body: file as unknown as string,
          bodySerializer: (b: unknown) => b as BodyInit,
          headers: { 'Content-Type': 'application/x-tar' },
        }),
      );
      notifications.show({ message: `${v.manifest.name} ${v.version} uploaded`, color: 'green' });
      await qc.invalidateQueries({ queryKey: ['custom-games'] });
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  async function remove(v: Version) {
    try {
      await unwrap(api.DELETE('/api/v1/custom-games/{id}/versions/{version}', { params: { path: { id: v.gameId, version: v.version } } }));
      await qc.invalidateQueries({ queryKey: ['custom-games'] });
    } catch (e) {
      fail(e);
    }
  }

  const games: Game[] = data?.items ?? [];
  return (
    <Stack>
      <Group justify="space-between">
        <Text size="sm" c="dimmed">
          Offline HTML5 games packaged as .tar (manifest.json, index.html and assets; spec 1.x or 2.0, a .zip holding the .tar is fine). Tablets
          download the newest version of each game. Arcade games (no learning goal) are played from the tablet's Games screen during screen time and
          never earn time.
        </Text>
        {admin && (
          <FileButton onChange={upload} accept=".tar,.zip,application/x-tar,application/zip">
            {(props) => (
              <Button {...props} loading={busy}>
                Upload .tar
              </Button>
            )}
          </FileButton>
        )}
      </Group>
      {games.length === 0 ? (
        <Text size="sm">No custom games yet.</Text>
      ) : (
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Game</Table.Th>
              <Table.Th>Version</Table.Th>
              <Table.Th>Grades</Table.Th>
              <Table.Th>Size</Table.Th>
              <Table.Th>SHA-256</Table.Th>
              <Table.Th>Sessions</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {games.flatMap((g) =>
              (g.versions ?? []).map((v, i) => (
                <Table.Tr key={g.id + v.version}>
                  <Table.Td>
                    {i === 0 ? (
                      <Stack gap={0}>
                        <Text size="sm">{g.name}</Text>
                        <Text size="xs" c="dimmed">
                          {g.id}
                        </Text>
                      </Stack>
                    ) : null}
                  </Table.Td>
                  <Table.Td>
                    <Group gap={4}>
                      {v.version}
                      {i === 0 && (
                        <Badge size="xs" variant="light">
                          newest
                        </Badge>
                      )}
                      <Tooltip
                        label={
                          [
                            v.manifest.orientation && `Orientation ${v.manifest.orientation.toLowerCase()}`,
                            v.manifest.graphicsBackend,
                            v.manifest.seedContract?.seedMode && `Seed: ${v.manifest.seedContract.seedMode.toLowerCase().replace(/_/g, ' ')}`,
                          ]
                            .filter(Boolean)
                            .join(' · ') || 'Spec 1.x'
                        }
                      >
                        <Badge size="xs" variant="outline">
                          spec {v.manifest.specVersion}
                        </Badge>
                      </Tooltip>
                      {v.manifest.curriculumStrands?.includes('ARCADE_REWARD') && (
                        <Badge size="xs" color="grape" variant="light">
                          arcade
                        </Badge>
                      )}
                    </Group>
                  </Table.Td>
                  <Table.Td>{(v.manifest.supportedGrades ?? []).join(' ')}</Table.Td>
                  <Table.Td>{kb(v.size)}</Table.Td>
                  <Table.Td>
                    <Tooltip label={v.packageHash}>
                      <Text size="xs" ff="monospace">
                        {v.packageHash.slice(0, 12)}…
                      </Text>
                    </Tooltip>
                  </Table.Td>
                  <Table.Td>{v.sessions}</Table.Td>
                  <Table.Td>
                    <Group gap={4} justify="end" wrap="nowrap">
                      <Button size="compact-sm" variant="light" onClick={() => setTrying(v)}>
                        Try
                      </Button>
                      {admin && (
                        <Tooltip label="Kept while sessions refer to it, so they can be replayed" disabled={v.sessions === 0}>
                          <Button size="compact-sm" variant="subtle" color="red" disabled={v.sessions > 0} onClick={() => remove(v)}>
                            Delete
                          </Button>
                        </Tooltip>
                      )}
                    </Group>
                  </Table.Td>
                </Table.Tr>
              )),
            )}
          </Table.Tbody>
        </Table>
      )}
      <TryModal v={trying} onClose={() => setTrying(null)} />
    </Stack>
  );
}

/** A child's rate limit and settings per custom game (how often it comes up is in the earning mix). */
export function CustomGameChildSettings() {
  const qc = useQueryClient();
  const admin = useMe().data?.role === 'admin';
  const kids = useChildren().data?.items ?? [];
  const games = useGames().data?.items ?? [];
  const [child, setChild] = useState<string | null>(null);
  const childId = child ?? kids[0]?.id ?? null;
  const saved = useQuery({
    queryKey: ['child-custom-games', childId],
    enabled: !!childId,
    queryFn: () => unwrap(api.GET('/api/v1/children/{id}/custom-games', { params: { path: { id: childId! } } })),
  });
  const [draft, setDraft] = useState<ChildGame[]>([]);
  useEffect(() => setDraft(saved.data?.items ?? []), [saved.data]);
  const update = (i: number, c: Partial<ChildGame>) => setDraft((d) => d.map((x, j) => (j === i ? { ...x, ...c } : x)));

  async function save() {
    if (!childId) return;
    try {
      await unwrap(api.PUT('/api/v1/children/{id}/custom-games', { params: { path: { id: childId } }, body: { items: draft } }));
      await qc.invalidateQueries({ queryKey: ['child-custom-games', childId] });
      notifications.show({ message: 'Saved. Tablets pick it up at their next sync.', color: 'green' });
    } catch (e) {
      fail(e);
    }
  }

  if (games.length === 0) return <Text size="sm">Upload a custom game first.</Text>;
  return (
    <Stack>
      <Select
        label="Child"
        data={kids.map((k) => ({ value: k.id, label: k.name }))}
        value={childId}
        onChange={setChild}
        allowDeselect={false}
        w={260}
      />
      {draft.map((c, i) => {
        const g = games.find((x) => x.id === c.gameId);
        if (!g) return null;
        return (
          <Stack key={c.gameId} gap="xs">
            <Group align="end">
              <Text fw={600} miw={200}>
                {g.name}
              </Text>
              <Text size="xs" c="dimmed">
                How often it comes up is set in the child's Earning question mix, like every other game.
              </Text>
            </Group>
            {
              <DynamicGameSettingsForm
                schema={g.versions?.[0]?.manifest.settingsSchema ?? []}
                value={c.settings ?? {}}
                onChange={(s) => update(i, { settings: s })}
                minSeconds={c.minSecondsPerPuzzle}
                onMinSeconds={(n) => update(i, { minSecondsPerPuzzle: n })}
                disabled={!admin}
              />
            }
          </Stack>
        );
      })}
      {admin && (
        <Group>
          <Button onClick={save}>Save</Button>
          <Button variant="default" onClick={() => setDraft(saved.data?.items ?? [])}>
            Discard
          </Button>
        </Group>
      )}
    </Stack>
  );
}

/** Played puzzles with their replay tuple; replay any in the sandboxed viewer. */
export function CustomGameSessions() {
  const kids = useChildren().data?.items ?? [];
  const games = useGames().data?.items ?? [];
  const seedMode = (s: Session) =>
    games.find((g) => g.id === s.gameId)?.versions?.find((v) => v.version === s.version)?.manifest.seedContract?.seedMode ?? 'FULL_DETERMINISTIC';
  const [child, setChild] = useState<string | null>(null);
  const { data } = useQuery({
    queryKey: ['custom-game-sessions', child],
    queryFn: () => unwrap(api.GET('/api/v1/custom-games/sessions', { params: { query: { child: child ?? undefined, limit: 100 } } })),
  });
  const [open, setOpen] = useState<Session | null>(null);
  const name = (id: string) => kids.find((k) => k.id === id)?.name ?? '—';
  const state = (s: Session) => {
    try {
      return JSON.parse(s.replayStateJson);
    } catch {
      return s.replayStateJson;
    }
  };
  return (
    <Stack>
      <Select
        label="Child"
        placeholder="Every child"
        clearable
        data={kids.map((k) => ({ value: k.id, label: k.name }))}
        value={child}
        onChange={setChild}
        w={260}
      />
      {(data?.items ?? []).length === 0 ? (
        <Text size="sm">No sessions yet.</Text>
      ) : (
        <Table striped>
          <Table.Thead>
            <Table.Tr>
              <Table.Th>Played</Table.Th>
              <Table.Th>Child</Table.Th>
              <Table.Th>Game</Table.Th>
              <Table.Th>Grade</Table.Th>
              <Table.Th>Result</Table.Th>
              <Table.Th>Score</Table.Th>
              <Table.Th>Earned</Table.Th>
              <Table.Th />
            </Table.Tr>
          </Table.Thead>
          <Table.Tbody>
            {(data?.items ?? []).map((s) => (
              <Table.Tr key={s.id}>
                <Table.Td>{new Date(s.playedAt).toLocaleString()}</Table.Td>
                <Table.Td>{name(s.childId)}</Table.Td>
                <Table.Td>
                  {s.gameId} {s.version}
                </Table.Td>
                <Table.Td>{s.grade}</Table.Td>
                <Table.Td>{s.passed ? <Badge color="green">Passed</Badge> : <Badge color="gray">Not passed</Badge>}</Table.Td>
                <Table.Td>
                  {s.score != null ? `${s.score}${s.maxScore != null ? ` / ${s.maxScore}` : ''}` : '—'}
                  {s.stars != null && ` ${'★'.repeat(s.stars)}`}
                  {s.durationMs != null && (
                    <Text span size="xs" c="dimmed">
                      {' '}
                      {Math.round(s.durationMs / 1000)} s
                    </Text>
                  )}
                </Table.Td>
                <Table.Td>{s.awardedSeconds ? `${Math.round(s.awardedSeconds / 6) / 10} min` : '—'}</Table.Td>
                <Table.Td>
                  <Button size="compact-sm" variant="light" onClick={() => setOpen(s)}>
                    Replay
                  </Button>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
      {open && (
        <Modal opened onClose={() => setOpen(null)} title={`Replay: ${open.gameId} ${open.version}, seed ${open.seed}`} size="xl">
          <SandboxedReplayViewer
            notExact={seedMode(open) !== 'FULL_DETERMINISTIC'}
            gameId={open.gameId}
            version={open.version}
            config={{ seed: open.seed, grade: open.grade, settings: open.settings ?? {}, replayMode: true, replayState: state(open) }}
          />
        </Modal>
      )}
    </Stack>
  );
}
