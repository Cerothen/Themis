import { Alert, Badge, Button, FileInput, Group, Loader, SegmentedControl, Select, Stack, Switch, Table, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { useCan } from '../api/hooks';
import { info } from '../help/help';
import { useConfirm } from '../kit/KtConfirm';
import { AppName } from '../kit/AppName';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { KtTextInput } from '../kit/KtInput';
import { useFormat } from '../lib/format';
import { appStoreId, playId } from '../lib/stores';
import { needed, rules } from '../lib/validate';
import { ended, failed, sendCommand, useAnswer } from './DeviceWindow';

type ManagerId = 'winget' | 'chocolatey' | 'unigetui';
type Source = 'file' | 'play' | 'appstore' | 'managers';
interface Manager { id: ManagerId; installed: boolean; error?: string }
interface Package { manager: ManagerId; id: string; name: string; version?: string; available?: string }
type Command = Schemas['Command'];

/** Product names, the same in every language. */
const MANAGERS: Record<ManagerId, string> = { winget: 'winget', chocolatey: 'Chocolatey', unigetui: 'UniGetUI' };
const SOURCES: Record<string, Source[]> = { android: ['file', 'play'], windows: ['managers', 'file'], ios: ['appstore'] };
/** What file types each system installs. */
const FILES: Record<string, string> = { android: '.apk,.apks,.apkm,.xapk', windows: '.exe,.msi,.msix,.msixbundle,.appx,.appxbundle' };
const JOBS = ['install_app', 'package_update', 'package_uninstall', 'install_manager', 'uninstall_app'];
const STATE_COLORS: Record<string, string> = { suspended: 'red', blocked: 'orange', disabled: 'gray' };

const result = <T,>(c?: Command) => c?.result as (T & { error?: string; message?: string }) | undefined;

/** Sends installs and the like, and keeps the list of them fresh. */
function useJobs(id: string) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const commands = useQuery({
    queryKey: ['device-commands', id],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands', { params: { path: { id } } })),
    refetchInterval: (q) => (q.state.data?.some((c) => JOBS.includes(c.kind) && !ended(c.status)) ? 3000 : 15_000),
  });
  const send = useMutation({
    mutationFn: (v: { kind: string; payload: unknown }) => sendCommand(id, v.kind, v.payload),
    onSuccess: (c) => {
      notifications.show({ message: t(c.status === 'queued' ? 'dev.queued' : 'dev.sent'), color: 'green' });
      void qc.invalidateQueries({ queryKey: ['device-commands', id] });
    },
    onError: failed,
  });
  return { commands: commands.data ?? [], send };
}
type Jobs = ReturnType<typeof useJobs>;

/** The last installs, updates and removals, with what came of them. */
function JobList({ id, commands }: { id: string; commands: Command[] }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const qc = useQueryClient();
  const jobs = commands.filter((c) => JOBS.includes(c.kind)).sort((a, b) => b.createdAt.localeCompare(a.createdAt)).slice(0, 6);
  const finished = jobs.filter((c) => ended(c.status)).length;
  useEffect(() => { void qc.invalidateQueries({ queryKey: ['device-apps', id] }); }, [finished, id, qc]);
  if (!jobs.length) return null;
  const what = (c: Command) => {
    const p = (c.payload ?? {}) as { name?: string; id?: string; package?: string; manager?: ManagerId };
    return p.name || p.id || p.package || (p.manager ? MANAGERS[p.manager] : '');
  };
  return (
    <KtFieldset legend={t('inst.recent')}>
      <Table>
        <Table.Tbody>
          {jobs.map((c) => (
            <Table.Tr key={c.id}>
              <Table.Td><Text size="sm">{t(`inst.job.${c.kind as 'install_app'}`, { name: what(c) })}</Text><Text size="xs" c="dimmed">{result(c)?.error ?? result(c)?.message ?? ''}</Text></Table.Td>
              <Table.Td>
                <Badge size="sm" variant="light" color={c.status === 'done' ? 'green' : c.status === 'failed' ? 'red' : 'blue'} leftSection={ended(c.status) || c.status === 'queued' ? undefined : <Loader size={8} />}>
                  {t(`inst.status.${c.status as 'done'}`)}
                </Badge>
              </Table.Td>
              <Table.Td><Text size="xs" c="dimmed">{fmt.relative(c.ackedAt ?? c.createdAt)}</Text></Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </KtFieldset>
  );
}

/** Installers on the server: upload one, put any of them on this device. */
function Files({ os, jobs }: { os: string; jobs: Jobs }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const [file, setFile] = useState<File | null>(null);
  const [args, setArgs] = useState('');
  const q = useQuery({ queryKey: ['app-files'], queryFn: () => unwrap(api.GET('/api/v1/app-files')) });
  const reload = () => void qc.invalidateQueries({ queryKey: ['app-files'] });
  const install = (f: Schemas['AppfilesFile']) => jobs.send.mutate({ kind: 'install_app', payload: { source: 'file', id: f.id } });
  const upload = useMutation({
    mutationFn: () => {
      const form = new FormData();
      form.set('file', file!);
      if (args.trim()) form.set('arguments', args.trim());
      return unwrap(api.POST('/api/v1/app-files', { body: form as never, bodySerializer: (b) => b as unknown as FormData }));
    },
    onSuccess: (f) => { setFile(null); setArgs(''); reload(); if (f.os === os) install(f); },
    onError: failed,
  });
  const drop = useMutation({ mutationFn: (id: string) => unwrap(api.DELETE('/api/v1/app-files/{id}', { params: { path: { id } } })), onSuccess: reload, onError: failed });
  return (
    <Stack gap="xs">
      <Group align="flex-start" className="kt-row">
        <FileInput {...info('installFile', t('inst.file'))} accept={FILES[os]} clearable value={file} onChange={setFile} style={{ flex: 1, minWidth: 200 }} />
        {os === 'windows' && <KtTextInput rule={rules.any} {...info('installArguments', t('inst.arguments'))} value={args} maxLength={500} onChange={(e) => setArgs(e.currentTarget.value)} />}
        <Button disabled={!file} loading={upload.isPending} onClick={() => upload.mutate()}>{t('inst.uploadInstall')}</Button>
      </Group>
      <KtDataTable
        rows={(q.data ?? []).filter((f) => f.os === os)}
        id={(f) => f.id}
        loading={q.isLoading}
        empty={t('inst.noFiles')}
        startSort={{ key: 'createdAt', direction: 'desc' }}
        columns={[
          { key: 'name', title: t('f.name'), card: 'title', value: (f) => f.name },
          { key: 'version', title: t('ops.version'), card: 'kv', value: (f) => f.version ?? '' },
          { key: 'fileName', title: t('ops.file'), card: 'kv', value: (f) => f.fileName },
          { key: 'size', title: t('inst.size'), card: 'kv', value: (f) => f.size, render: (f) => t('inst.mb', { n: fmt.number(Math.max(0.1, Math.round(f.size / 1e5) / 10)) }) },
          { key: 'createdAt', title: t('f.when'), card: 'kv', value: (f) => f.createdAt, render: (f) => fmt.dateTime(f.createdAt) },
        ]}
        actions={[
          { label: t('inst.install'), button: true, onClick: install },
          { label: t('common.delete'), color: 'red', onClick: async (f) => { if (await confirm({ title: t('inst.deleteFile'), body: f.fileName, confirmLabel: t('common.delete'), danger: true })) drop.mutate(f.id); } },
        ]}
      />
    </Stack>
  );
}

/** An app of Google Play or the App Store, by its link or id. */
function Store({ source, jobs }: { source: 'play' | 'appstore'; jobs: Jobs }) {
  const { t } = useTranslation();
  const [text, setText] = useState('');
  const play = source === 'play';
  const rule = play ? rules.playApp : rules.appStoreApp;
  return (
    <Stack gap="xs">
      <Text size="xs" c="dimmed">{t(play ? 'inst.playHint' : 'inst.appstoreHint')}</Text>
      <Group align="flex-start" className="kt-row">
        <KtTextInput rule={rule} {...info(play ? 'playApp' : 'appStoreApp', t('inst.link'))} value={text} onChange={(e) => setText(e.currentTarget.value)} style={{ flex: 1 }} />
        <Button disabled={!!needed(rule)(text)} loading={jobs.send.isPending} onClick={() => jobs.send.mutate({ kind: 'install_app', payload: { source, id: (play ? playId : appStoreId)(text) } }, { onSuccess: () => setText('') })}>{t('inst.install')}</Button>
      </Group>
    </Stack>
  );
}

/** Follows a command whose answer is wanted here. */
function useAsk<T>(id: string, kind: string) {
  const [asked, setAsked] = useState<string | null>(null);
  const answer = useAnswer(id, asked).data;
  const ask = useMutation({ mutationFn: (payload: unknown) => sendCommand(id, kind, payload), onSuccess: (c) => setAsked(c.id), onError: failed });
  return { ask: ask.mutate, busy: ask.isPending || (!!asked && !ended(answer?.status)), waiting: answer?.status === 'queued', answer: answer?.status === 'done' ? result<T>(answer) : undefined, error: answer?.status === 'failed' ? result<T>(answer)?.error ?? '?' : '', at: answer?.ackedAt };
}

/** winget, Chocolatey and UniGetUI on a Windows computer: what they have installed, search, updates, and their own setup. */
function Managers({ id, jobs }: { id: string; jobs: Jobs }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const can = useCan()('devices.install');
  const list = useAsk<{ managers: Manager[]; packages: Package[] }>(id, 'package_list');
  const search = useAsk<{ packages: Package[] }>(id, 'package_search');
  const [query, setQuery] = useState('');
  const [from, setFrom] = useState<ManagerId>('winget');
  // Until it is asked again, the last answer will do.
  const last = jobs.commands.filter((c) => c.kind === 'package_list' && c.status === 'done').sort((a, b) => b.createdAt.localeCompare(a.createdAt))[0];
  const now = list.answer ?? result<{ managers: Manager[]; packages: Package[] }>(last);
  const at = list.answer ? list.at : last?.ackedAt;
  const managers = now?.managers ?? [];
  const ready = managers.filter((m) => m.installed);
  const chosen = ready.some((m) => m.id === from) ? from : ready[0]?.id;
  const install = (p: Package) => jobs.send.mutate({ kind: 'install_app', payload: { source: p.manager, id: p.id, name: p.name } });
  const act = (kind: string) => (p: Package) => jobs.send.mutate({ kind, payload: { manager: p.manager, id: p.id, name: p.name } });
  const shared = [
    { key: 'name', title: t('f.name'), card: 'title' as const, filter: 'text' as const, search: (p: Package) => `${p.name}\n${p.id}`, value: (p: Package) => p.name },
    { key: 'id', title: t('inst.packageId'), card: 'kv' as const, filter: 'text' as const, value: (p: Package) => p.id },
    { key: 'version', title: t('ops.version'), card: 'kv' as const, value: (p: Package) => p.version ?? '' },
  ];
  const find = () => chosen && !needed(rules.packageQuery)(query) && search.ask({ manager: chosen, query: query.trim() });
  return (
    <Stack gap="xs">
      <Group justify="space-between">
        <Text size="xs" c="dimmed">{at ? t('inst.listedAt', { when: fmt.relative(at) }) : t('inst.managersHint')}</Text>
        <Button size="compact-sm" variant="light" loading={list.busy} onClick={() => list.ask({})}>{t(now ? 'inst.listAgain' : 'inst.list')}</Button>
      </Group>
      {list.waiting && <Text size="sm" c="dimmed">{t('files.waiting')}</Text>}
      {list.error && <Alert color="red">{list.error}</Alert>}
      {managers.map((m) => (
        <Group key={m.id} gap="xs">
          <Text size="sm" fw={600} w={100}>{MANAGERS[m.id]}</Text>
          <Badge size="sm" variant="light" color={m.installed ? 'green' : 'gray'}>{t(m.installed ? 'inst.managerThere' : 'inst.managerMissing')}</Badge>
          {!m.installed && can && <Button size="compact-xs" onClick={() => jobs.send.mutate({ kind: 'install_manager', payload: { manager: m.id } })}>{t('inst.addManager', { name: MANAGERS[m.id] })}</Button>}
          {m.error && <Text size="xs" c="red">{m.error}</Text>}
        </Group>
      ))}
      {chosen && can && (
        <form onSubmit={(e) => { e.preventDefault(); e.stopPropagation(); find(); }}>
          <Group align="flex-start" className="kt-row">
            <Select label={t('inst.searchIn')} data={ready.map((m) => ({ value: m.id, label: MANAGERS[m.id] }))} value={chosen} onChange={(v) => v && setFrom(v as ManagerId)} allowDeselect={false} />
            <KtTextInput rule={rules.packageQuery} {...info('packageQuery', t('inst.search'))} value={query} onChange={(e) => setQuery(e.currentTarget.value)} style={{ flex: 1 }} />
            <Button type="submit" loading={search.busy} disabled={!!needed(rules.packageQuery)(query)}>{t('inst.find')}</Button>
          </Group>
        </form>
      )}
      {search.error && <Alert color="red">{search.error}</Alert>}
      {search.answer && <KtDataTable rows={search.answer.packages ?? []} id={(p) => `${p.manager} ${p.id}`} columns={shared} actions={[{ label: t('inst.install'), button: true, onClick: install }]} empty={t('inst.nothingFound')} />}
      {now && (
        <>
          <Text size="sm" fw={600}>{t('inst.installed')}</Text>
          <KtDataTable
            rows={now.packages ?? []}
            id={(p) => `${p.manager} ${p.id}`}
            columns={[
              ...shared,
              { key: 'available', title: t('inst.available'), card: 'badge', value: (p) => p.available ?? '', render: (p) => p.available && <Badge size="sm" color="teal">{p.available}</Badge> },
              { key: 'manager', title: t('inst.manager'), card: 'kv', filter: 'select', value: (p) => MANAGERS[p.manager] },
            ]}
            actions={can ? [
              { label: t('inst.update'), button: true, hidden: (p) => !p.available, onClick: act('package_update') },
              { label: t('dev.uninstall'), color: 'red', onClick: async (p) => { if (await confirm({ title: t('dev.uninstall'), body: p.name, confirmLabel: t('dev.uninstall'), danger: true })) act('package_uninstall')(p); } },
            ] : undefined}
          />
        </>
      )}
    </Stack>
  );
}

function InstallCard({ id, os, jobs }: { id: string; os: string; jobs: Jobs }) {
  const { t } = useTranslation();
  const can = useCan();
  const sources = (SOURCES[os] ?? []).filter((s) => s === 'managers' || can('devices.install'));
  const [chosen, setChosen] = useState<Source>(sources[0]);
  if (!sources.length) return null;
  return (
    <KtFieldset legend={t('inst.title')}>
      <Stack gap="sm">
        {sources.length > 1 && <SegmentedControl aria-label={t('inst.title')} data={sources.map((s) => ({ value: s, label: t(`inst.from.${s}`) }))} value={chosen} onChange={(v) => setChosen(v as Source)} style={{ alignSelf: 'flex-start' }} />}
        {chosen === 'file' && <Files os={os} jobs={jobs} />}
        {(chosen === 'play' || chosen === 'appstore') && <Store source={chosen} jobs={jobs} />}
        {chosen === 'managers' && <Managers id={id} jobs={jobs} />}
      </Stack>
    </KtFieldset>
  );
}

/** Installed apps with what holds them back, and ways to add, suspend or remove them. */
export function DeviceAppsPanel({ id, os }: { id: string; os: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const confirm = useConfirm();
  const jobs = useJobs(id);
  const { send } = jobs;
  const [all, setAll] = useState(false);
  const q = useQuery({ queryKey: ['device-apps', id], queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/apps', { params: { path: { id } } })), refetchInterval: 15_000 });
  const remove = async (a: Schemas['DevicesInstalledApp']) => {
    if (await confirm({ title: t('dev.uninstall'), body: a.wakes ? t('dev.wakeAppRemove', { name: a.label || a.package }) : a.label || a.package, confirmLabel: t('dev.uninstall'), danger: true })) send.mutate({ kind: 'uninstall_app', payload: { package: a.package } });
  };
  const state = (a: Schemas['DevicesInstalledApp']) => (a.state ? t(`dev.appState.${a.state as 'blocked'}`) : a.own ? t('dev.ownApp') : a.wakes ? t('dev.wakeApp') : '');
  return (
    <Stack>
      <InstallCard id={id} os={os} jobs={jobs} />
      <JobList id={id} commands={jobs.commands} />
      <Switch label={t('dev.backgroundApps')} checked={all} onChange={(e) => setAll(e.currentTarget.checked)} />
      <KtDataTable
        rows={(q.data ?? []).filter((a) => all || a.launchable)}
        id={(a) => a.package}
        loading={q.isLoading}
        columns={[
          { key: 'label', title: t('f.name'), card: 'title', filter: 'text', search: (a) => `${a.label}\n${a.package}`, value: (a) => a.label || a.package, render: (a) => <AppName id={a.package} label={a.label} /> },
          { key: 'state', title: t('dev.tab.status'), card: 'badge', filter: 'select', value: state, render: (a) => (a.state ? <Badge size="sm" variant="light" color={STATE_COLORS[a.state]}>{state(a)}</Badge> : (a.own || a.wakes) && <Badge size="sm" variant="light">{state(a)}</Badge>) },
          { key: 'package', title: t('f.packageName'), card: 'kv', filter: 'text', value: (a) => a.package },
          { key: 'version', title: t('ops.version'), card: 'kv', value: (a) => a.version ?? '' },
          { key: 'category', title: t('f.category'), card: 'kv', filter: 'select', value: (a) => (a.category ? t(`appCategory.${a.category}`) : '') },
          { key: 'system', title: t('dev.system'), card: 'badge', filter: 'select', value: (a) => (a.system ? t('dev.system') : '') },
        ]}
        actions={can('devices.command') ? [
          { label: t('dev.suspend'), hidden: (a) => !!a.own || !!a.wakes || a.state === 'suspended', onClick: (a) => send.mutate({ kind: 'suspend_app', payload: { package: a.package } }) },
          { label: t('dev.unsuspend'), hidden: (a) => !!a.own && a.state !== 'suspended', onClick: (a) => send.mutate({ kind: 'unsuspend_app', payload: { package: a.package } }) },
          { label: t('dev.uninstall'), color: 'red', hidden: (a) => !!a.own, onClick: (a) => void remove(a) },
        ] : undefined}
      />
    </Stack>
  );
}
