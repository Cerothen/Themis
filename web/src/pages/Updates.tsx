import { Alert, Anchor, Badge, Button, Card, Checkbox, Group, Loader, Select, NumberInput, Spoiler, Stack, Switch, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { codeFor, errorText } from '../api/errors';
import { useConfirm } from '../kit/KtConfirm';
import { KtCommandBlock } from '../kit/KtCommandBlock';
import { info } from '../help/help';
import { KtFieldset } from '../kit/KtFieldset';
import { useFormat } from '../lib/format';

type Updates = Schemas['Updates'];
type Settings = Updates['settings'];
const KEY = ['updates'];

/** Settings > Updates: this server's version, newer releases, and when to install them. */
export function UpdateSettings() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const qc = useQueryClient();
  const confirm = useConfirm();
  const q = useQuery({ queryKey: KEY, queryFn: () => unwrap(api.GET('/api/v1/updates')), refetchInterval: (s) => (s.state.data?.installing || s.state.data?.agents.running ? 2000 : false) });
  const u = q.data;

  const done = (r: Updates) => qc.setQueryData(KEY, r);
  const failed = (e: unknown) => { notifications.show({ message: errorText(e), color: 'red' }); void q.refetch(); };
  const save = useMutation({ mutationFn: (b: Settings) => unwrap(api.PUT('/api/v1/updates/settings', { body: b })), onSuccess: done, onError: failed });
  const check = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/updates/check')), onSuccess: done, onError: failed });
  const install = useMutation({ mutationFn: (body: { version: string; agents: boolean }) => unwrap(api.POST('/api/v1/updates/install', { body })), onSuccess: done, onError: failed });
  const fetchAgents = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/updates/agents')), onSuccess: done, onError: failed });

  if (q.isError && !u) return <Alert color="blue">{errorText(q.error)}</Alert>;
  if (!u) return null;
  const s = u.settings;
  const possible = u.install.how !== 'manual';
  const others = (u.releases ?? []).filter((r) => r.version !== u.latest?.version);
  const problem = u.checkError && (codeFor(0, u.checkError) === 'no_releases' ? t('errors.no_releases') : `${t('up.checkFailed')} ${u.checkError}`);
  const start = async (version: string) => {
    let agents = !!s.agents;
    const choice = { label: t('up.agents'), hint: t('up.agentsHint'), on: agents, set: (on: boolean) => { agents = on; } };
    if (await confirm({ title: t('up.installTitle', { version }), body: t('up.installBody'), confirmLabel: t('up.install'), choice })) install.mutate({ version, agents });
  };
  const status = u.installing ? null : u.available ? <Badge color="blue">{t('up.available')}</Badge> : u.checkedAt && !u.checkError && u.latest ? <Badge color="green">{t('up.newest')}</Badge> : null;

  return (
    <Stack>
      <KtFieldset legend={t('up.version')}>
        <Group justify="space-between">
          <Group gap="xs"><Text fw={600}>{u.current}</Text>{status}</Group>
          <Group gap="xs">
            <Button variant="light" loading={check.isPending} disabled={!!u.installing} onClick={() => check.mutate()}>{t('up.check')}</Button>
            {u.available && u.latest && possible && !u.installing && <Button loading={install.isPending} onClick={() => void start(u.latest!.version)}>{t('up.installVersion', { version: u.latest.version })}</Button>}
          </Group>
        </Group>
        <Text size="xs" c="dimmed">{u.checkedAt ? t('up.checkedAt', { time: fmt.dateTime(u.checkedAt) }) : t('up.neverChecked')}</Text>
        {u.installing && <Alert color="blue" icon={<Loader size="xs" />} title={t('up.installing', { version: u.installing })}>{t('up.installingHint')}</Alert>}
        {u.installError && <Alert color="red" title={t('up.installFailed')}>{u.installError}</Alert>}
        {problem && <Alert color="yellow">{problem}</Alert>}
        {!possible && <Alert color="blue" variant="light">{t(`up.manual.${u.install.reason ?? 'no_permission'}`)}</Alert>}
        {u.install.reason === 'no_permission' && <KtCommandBlock command="sudo themis update" />}
        {u.available && u.latest && <Notes r={u.latest} />}
      </KtFieldset>
      {(u.agents.available || u.agents.running || u.agents.error) && (
        <KtFieldset legend={t('tabs.agents')}>
          {u.agents.running
            ? <Alert color="blue" icon={<Loader size="xs" />} title={t('up.agentsRunning')}>{u.installing ? t('up.agentsAfter') : t('up.agentsRunningHint')}</Alert>
            : u.agents.available && (
              <Group justify="space-between">
                <Stack gap={0}>
                  <Text size="sm">{t('up.agentsNewer', { version: u.agents.version, systems: (u.agents.systems ?? []).map((x) => t(`os.${x}`)).join(', ') })}</Text>
                  <Text size="xs" c="dimmed">{t('up.agentsHint')}</Text>
                </Stack>
                <Button loading={fetchAgents.isPending} disabled={!!u.installing} onClick={() => fetchAgents.mutate()}>{t('up.agentsGet')}</Button>
              </Group>
            )}
          {u.agents.error && <Alert color="red" title={t('up.agentsFailed')}>{u.agents.error}</Alert>}
        </KtFieldset>
      )}
      <KtFieldset legend={t('up.when')}>
        <Select label={t('up.mode')} allowDeselect={false} value={s.mode} data={(['off', 'notify', 'auto'] as const).map((value) => ({ value, label: t(`up.modes.${value}`) }))} description={t(`up.modeHints.${s.mode}`)} onChange={(v) => v && save.mutate({ ...s, mode: v as Settings['mode'] })} />
        {s.mode !== 'off' && <NumberInput {...info('checkEvery', t('up.interval'))} min={1} max={720} allowDecimal={false} defaultValue={s.intervalHours} onBlur={(e) => { const n = Math.min(720, Math.max(1, Number(e.currentTarget.value) || 24)); if (n !== s.intervalHours) save.mutate({ ...s, intervalHours: n }); }} />}
        <Switch label={t('up.previews')} description={t('up.previewsHint')} checked={s.previews} onChange={(e) => save.mutate({ ...s, previews: e.currentTarget.checked })} />
        <Checkbox wrapperProps={{ 'data-saved': true }} label={t('up.agents')} description={`${t('up.agentsHint')} ${t(`up.agentsWhen.${s.mode}`)}`} checked={!!s.agents} onChange={(e) => save.mutate({ ...s, agents: e.currentTarget.checked })} />
      </KtFieldset>
      {others.length > 0 && <KtFieldset legend={t('up.others')}>{others.map((r) => <Notes key={r.version} r={r} mine={r.version === u.current} />)}</KtFieldset>}
    </Stack>
  );
}

function Notes({ r, mine }: { r: NonNullable<Updates['latest']>; mine?: boolean }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  return (
    <Card withBorder padding="sm">
      <Group gap="xs" mb="xs">
        {r.url ? <Anchor href={r.url} target="_blank" rel="noreferrer" fw={600} size="sm">{r.version}</Anchor> : <Text fw={600} size="sm">{r.version}</Text>}
        <Text size="xs" c="dimmed">{fmt.date(r.published)}</Text>
        {r.prerelease && <Badge size="sm" variant="light" color="gray">{t('up.preview')}</Badge>}
        {mine && <Badge size="sm" variant="light" color="green">{t('up.installed')}</Badge>}
      </Group>
      <Spoiler maxHeight={120} showLabel={t('up.more')} hideLabel={t('up.less')}><Text size="sm" style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>{r.notes.trim() || t('up.noNotes')}</Text></Spoiler>
    </Card>
  );
}
