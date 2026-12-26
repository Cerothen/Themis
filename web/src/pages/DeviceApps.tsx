import { Alert, Badge, Button, Group, SegmentedControl, Select, Stack, Switch, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { useCan } from '../api/hooks';
import { PickLink } from '../entities/forms/ui';
import { info } from '../help/help';
import { useConfirm } from '../kit/KtConfirm';
import { AppName } from '../kit/AppName';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { KtTextInput } from '../kit/KtInput';
import { byName } from '../kit/KtOrderedLinks';
import { fromStore, managerOf, MANAGERS, mergeApps, type AppRow, type ManagerId, type Package, type PackageList, type Required } from '../lib/deviceApps';
import { useFormat } from '../lib/format';
import { newerSoftware, softwareKey, softwareQuery, titled, type Software } from '../lib/software';
import { appStoreId, playId } from '../lib/stores';
import { needed, rules } from '../lib/validate';
import { ended, failed, sendCommand, useAnswer } from './DeviceWindow';
import './SoftwareEditor';

type Source = 'file' | 'play' | 'appstore' | 'managers';
type Command = Schemas['Command'];

const SOURCES: Record<string, Source[]> = { android: ['file', 'play'], windows: ['file', 'managers'], ios: ['file', 'appstore'] };
const JOBS = ['install_app', 'package_update', 'package_uninstall', 'install_manager', 'uninstall_app', 'backup_app'];
const STATE_COLORS: Record<string, string> = { suspended: 'red', blocked: 'orange', disabled: 'gray' };

const result = <T,>(c?: Command) => c?.result as (T & { error?: string; message?: string }) | undefined;

/** Sends installs and the like. What comes of them is told when they end, on whatever tab the person is by then. */
function useJobs(id: string) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [sent, setSent] = useState<string[]>([]);
  const commands = useQuery({
    queryKey: ['device-commands', id],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands', { params: { path: { id } } })),
    refetchInterval: (q) => (q.state.data?.some((c) => [...JOBS, 'package_list'].includes(c.kind) && !ended(c.status)) ? 3000 : 15_000),
  });
  const list = commands.data ?? [];
  const finished = list.filter((c) => JOBS.includes(c.kind) && ended(c.status)).length;
  useEffect(() => {
    for (const k of ['device-apps', 'required-software']) void qc.invalidateQueries({ queryKey: [k, id] });
    void qc.invalidateQueries({ queryKey: softwareQuery.queryKey });
  }, [finished, id, qc]);
  useEffect(() => {
    const done = list.filter((c) => sent.includes(c.id) && ended(c.status));
    if (!done.length) return;
    setSent((l) => l.filter((x) => !done.some((c) => c.id === x)));
    for (const c of done) {
      const p = (c.payload ?? {}) as { name?: string; id?: string; package?: string; manager?: ManagerId };
      const name = p.name || p.package || p.id || (p.manager ? MANAGERS[p.manager] : '');
      notifications.hide(c.id);
      notifications.show({ title: `${t(`inst.job.${c.kind as 'install_app'}`, { name })}: ${t(`inst.status.${c.status as 'done'}`)}`, message: result(c)?.error ?? result(c)?.message ?? '', color: c.status === 'done' ? 'green' : 'red', autoClose: c.status === 'done' ? 6000 : 20_000 });
    }
  }, [commands.data, sent, t]);
  const send = useMutation({
    mutationFn: (v: { kind: string; payload: unknown }) => sendCommand(id, v.kind, v.payload),
    onSuccess: (c) => {
      // The result takes the place of this one.
      notifications.show({ id: c.id, message: t(c.status === 'queued' ? 'dev.queued' : 'dev.sent'), color: 'green' });
      if (JOBS.includes(c.kind)) setSent((l) => [...l, c.id]);
      for (const k of ['device-commands', 'required-software']) void qc.invalidateQueries({ queryKey: [k, id] });
    },
    onError: failed,
  });
  return { commands: list, loaded: commands.isSuccess, send };
}
type Jobs = ReturnType<typeof useJobs>;

/** A software of the library, chosen or uploaded right here. */
function Library({ os, jobs }: { os: string; jobs: Jobs }) {
  const { t } = useTranslation();
  const [chosen, setChosen] = useState<string>();
  const list = (useQuery(softwareQuery).data ?? []).filter((f) => f.os === os);
  const several = (f: Software) => list.some((x) => x !== f && softwareKey(x) === softwareKey(f));
  const options = [...list].sort((a, b) => byName(a.name, b.name) || Number(b.active) - Number(a.active)).map((f) => ({ value: f.id, label: titled(f), hint: f.active && several(f) ? t('sw.active') : undefined }));
  return (
    <Group align="flex-start" className="kt-row">
      <div style={{ flex: '1 1 260px' }}>
        <PickLink kind="app-file" perm="devices.install" initial={{ os }} label={t('tabs.software')} placeholder={t(options.length ? 'sw.choose' : 'sw.none')} options={options} value={list.some((f) => f.id === chosen) ? chosen : undefined} onChange={setChosen} clearable ro={false} />
      </div>
      <Button disabled={!list.some((f) => f.id === chosen)} loading={jobs.send.isPending} onClick={() => jobs.send.mutate({ kind: 'install_app', payload: { source: 'file', id: chosen } })}>{t('inst.install')}</Button>
    </Group>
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

const LIST_AGE = 60 * 60_000;

/**
 * What a Windows computer has installed and from where. It is asked by itself when the last answer is
 * old or something was installed since; until the new one comes, the last will do.
 */
function usePackages(id: string, on: boolean, jobs: Jobs) {
  const qc = useQueryClient();
  const [sent, setSent] = useState<string>();
  const newest = (l: Command[]) => l.reduce<Command | undefined>((a, b) => (a && a.createdAt >= b.createdAt ? a : b), undefined);
  const lists = jobs.commands.filter((c) => c.kind === 'package_list');
  const asked = newest(lists), done = newest(lists.filter((c) => c.status === 'done'));
  const { mutate: ask, isPending, isError } = useMutation({
    mutationFn: () => sendCommand(id, 'package_list', {}),
    onSuccess: (c) => { setSent(c.id); void qc.invalidateQueries({ queryKey: ['device-commands', id] }); },
    onError: failed,
  });
  const busy = isPending || (!!asked && !ended(asked.status)) || (!!sent && !lists.some((c) => c.id === sent));
  const changed = jobs.commands.some((c) => JOBS.includes(c.kind) && c.kind !== 'backup_app' && ended(c.status) && !!asked && (c.ackedAt ?? '') > asked.createdAt);
  const old = !asked || changed || Date.now() - Date.parse(asked.createdAt) > LIST_AGE;
  const due = on && jobs.loaded && old && !busy && !isError;
  useEffect(() => { if (due) ask(); }, [due, ask]);
  const now = result<PackageList>(done);
  return { ask: () => ask(), busy, waiting: asked?.status === 'queued', error: asked?.status === 'failed' ? result(asked)?.error ?? '?' : '', at: done?.ackedAt, managers: now?.managers ?? [], packages: now?.packages };
}
type Packages = ReturnType<typeof usePackages>;

/** winget, Chocolatey and UniGetUI on a Windows computer: their own setup, and search. What they installed is in the table of apps. */
function Managers({ id, jobs, list }: { id: string; jobs: Jobs; list: Packages }) {
  const { t } = useTranslation();
  const can = useCan()('devices.install', id);
  const search = useAsk<{ packages: Package[] }>(id, 'package_search');
  const [query, setQuery] = useState('');
  const [from, setFrom] = useState<ManagerId>('winget');
  const { managers } = list;
  const ready = managers.filter((m) => m.installed);
  const chosen = ready.some((m) => m.id === from) ? from : ready[0]?.id;
  const install = (p: Package) => jobs.send.mutate({ kind: 'install_app', payload: { source: p.manager, id: p.id, name: p.name } });
  const columns = [
    { key: 'name', title: t('f.name'), card: 'title' as const, filter: 'text' as const, search: (p: Package) => `${p.name}\n${p.id}`, value: (p: Package) => p.name },
    { key: 'id', title: t('inst.packageId'), card: 'kv' as const, filter: 'text' as const, value: (p: Package) => p.id },
    { key: 'version', title: t('ops.version'), card: 'kv' as const, value: (p: Package) => p.version ?? '' },
  ];
  const find = () => chosen && !needed(rules.packageQuery)(query) && search.ask({ manager: chosen, query: query.trim() });
  return (
    <Stack gap="xs">
      {!managers.length && <Text size="xs" c="dimmed">{t(list.busy ? 'inst.listing' : 'inst.managersHint')}</Text>}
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
      {search.answer && <KtDataTable rows={search.answer.packages ?? []} id={(p) => `${p.manager} ${p.id}`} columns={columns} actions={[{ label: t('inst.install'), button: true, onClick: install }]} empty={t('inst.nothingFound')} />}
    </Stack>
  );
}

function InstallCard({ id, os, jobs, list }: { id: string; os: string; jobs: Jobs; list: Packages }) {
  const { t } = useTranslation();
  const can = useCan();
  const sources = (SOURCES[os] ?? []).filter((s) => s === 'managers' || can('devices.install', id));
  const [chosen, setChosen] = useState<Source>(sources[0]);
  if (!sources.length) return null;
  return (
    <KtFieldset legend={t('inst.title')}>
      <Stack gap="sm">
        {sources.length > 1 && <SegmentedControl aria-label={t('inst.title')} data={sources.map((s) => ({ value: s, label: t(`inst.from.${s}`) }))} value={chosen} onChange={(v) => setChosen(v as Source)} style={{ alignSelf: 'flex-start' }} />}
        {chosen === 'file' && <Library os={os} jobs={jobs} />}
        {(chosen === 'play' || chosen === 'appstore') && <Store source={chosen} jobs={jobs} />}
        {chosen === 'managers' && <Managers id={id} jobs={jobs} list={list} />}
      </Stack>
    </KtFieldset>
  );
}

/** Installed apps with what holds them back, those that should be installed, and ways to add, suspend or remove them. */
export function DeviceAppsPanel({ id, os, groups }: { id: string; os: string; /** Where the software groups of the device are chosen. */ groups?: ReactNode }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const confirm = useConfirm();
  const jobs = useJobs(id);
  const { send } = jobs;
  const windows = os === 'windows';
  const list = usePackages(id, windows, jobs);
  const [all, setAll] = useState(false);
  const q = useQuery({ queryKey: ['device-apps', id], queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/apps', { params: { path: { id } } })), refetchInterval: 15_000 });
  const required = useQuery({ queryKey: ['required-software', id], queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/required-software', { params: { path: { id } } })), refetchInterval: 15_000 }).data ?? [];
  // Only Android keeps the installers of its apps.
  const backs = os === 'android' && can('devices.install', id);
  const library = useQuery({ ...softwareQuery, enabled: backs }).data;
  const saved = useMemo(() => {
    const by = new Map<string, Software>();
    for (const f of library ?? []) if (f.os === os && f.source === 'file' && f.packageName && !(by.has(f.packageName) && newerSoftware(by.get(f.packageName)!, f))) by.set(f.packageName, f);
    return by;
  }, [library, os]);
  const rows = useMemo(() => mergeApps(q.data ?? [], required, list.packages ?? [], all), [q.data, required, list.packages, all]);
  /** Its package manager can update and remove it. */
  const packaged = (a: AppRow) => !!a.pkg && a.pkg.manager !== 'manual' && can('devices.install', id);
  const source = (a: AppRow) => (a.missing || a.own ? '' : a.pkg && a.pkg.manager !== 'manual' ? managerOf(a.pkg) : fromStore(a.package) ? 'Microsoft Store' : a.system ? 'Windows' : a.pkg || list.packages ? t('inst.manual') : '');
  const remove = async (a: AppRow) => {
    const name = a.label || a.package;
    const body = [a.wakes ? t('dev.wakeAppRemove', { name }) : name, a.required && t('sw.comesBack', { groups: a.required.groups?.join(', ') })].filter(Boolean).join(' ');
    if (await confirm({ title: t('dev.uninstall'), body, confirmLabel: t('dev.uninstall'), danger: true })) send.mutate(packaged(a) ? { kind: 'package_uninstall', payload: { manager: a.pkg!.manager, id: a.pkg!.id, name: a.pkg!.name } } : { kind: 'uninstall_app', payload: { package: a.package, name } });
  };
  const install = (r: Required) => send.mutate({ kind: 'install_app', payload: { source: r.fileId ? 'file' : r.source, id: r.fileId ?? r.package, name: r.name } });
  // An iPhone never tells what is on it.
  const unsure = (a: AppRow) => a.required?.state === 'unknown' || os === 'ios';
  const state = (a: AppRow) => (a.missing ? t(unsure(a) ? 'sw.notKnown' : 'sw.notInstalled') : a.state ? t(`dev.appState.${a.state as 'blocked'}`) : a.own ? t('dev.ownApp') : a.wakes ? t('dev.wakeApp') : '');
  /** How far an app that a group asks for is. */
  const why = (r?: Required) => r && r.state !== 'installed' && [
    t(`sw.state.${r.state}`, { version: r.version }), r.state === 'failed' ? r.message?.replace(/([^.!?])$/, '$1.') : '', r.nextTry && r.state !== 'waiting' ? t('sw.nextTry', { when: fmt.relative(r.nextTry) }) : '',
  ].filter(Boolean).join(' ');
  const badge = (a: AppRow) => (a.missing ? <Badge size="sm" color={unsure(a) ? 'gray' : 'red'}>{state(a)}</Badge>
    : a.state ? <Badge size="sm" variant="light" color={STATE_COLORS[a.state]}>{state(a)}</Badge> : (a.own || a.wakes) && <Badge size="sm" variant="light">{state(a)}</Badge>);
  return (
    <Stack>
      <InstallCard id={id} os={os} jobs={jobs} list={list} />
      {groups}
      <Switch label={t('dev.backgroundApps')} checked={all} onChange={(e) => setAll(e.currentTarget.checked)} />
      {windows && (
        <Group justify="space-between" gap="xs">
          <Text size="xs" c="dimmed">{[list.at && t('inst.sourcesAt', { when: fmt.relative(list.at) }), list.waiting ? t('files.waiting') : list.busy && t('inst.listing')].filter(Boolean).join(' ')}</Text>
          <Button size="compact-sm" variant="light" loading={list.busy} onClick={list.ask}>{t('inst.listAgain')}</Button>
        </Group>
      )}
      {list.error && <Alert color="red">{list.error}</Alert>}
      <KtDataTable
        rows={rows}
        id={(a) => a.key}
        loading={q.isLoading}
        first={(a) => !!a.missing}
        columns={[
          { key: 'label', title: t('f.name'), card: 'title', filter: 'text', width: 200, search: (a) => `${a.label}\n${a.package}\n${a.pkg?.id ?? ''}`, value: (a) => a.label || a.package, render: (a) => <AppName id={a.package} label={a.label} /> },
          { key: 'state', title: t('dev.tab.status'), card: 'badge', filter: 'select', width: 190, value: state, render: (a) => <Stack gap={2} align="flex-start">{badge(a)}{why(a.required) && <Text size="xs" c="dimmed">{why(a.required)}</Text>}</Stack> },
          ...(windows ? [
            { key: 'source', title: t('inst.source'), card: 'kv' as const, filter: 'select' as const, width: 170, value: source, render: (a: AppRow) => <>{source(a)}{a.pkg && a.pkg.manager !== 'manual' && !a.listed && <Text size="xs" c="dimmed" style={{ overflowWrap: 'anywhere' }}>{a.pkg.id}</Text>}</> },
            { key: 'available', title: t('inst.available'), card: 'badge' as const, value: (a: AppRow) => a.pkg?.available ?? '', render: (a: AppRow) => a.pkg?.available && <Badge size="sm" color="teal">{a.pkg.available}</Badge> },
          ] : []),
          ...(required.length ? [{ key: 'groups', title: t('sw.groupColumn'), card: 'kv' as const, filter: 'text' as const, value: (a: AppRow) => a.required?.groups?.join(', ') ?? '' }] : []),
          { key: 'package', title: t('f.packageName'), card: 'kv', filter: 'text', value: (a) => a.package },
          { key: 'version', title: t('ops.version'), card: 'kv', value: (a) => a.version ?? '' },
          ...(backs ? [{ key: 'saved', title: t('dev.onServer'), card: 'kv' as const, value: (a: AppRow) => saved.get(a.package)?.version ?? '' }] : []),
          { key: 'category', title: t('f.category'), card: 'kv', filter: 'select', value: (a) => (a.category ? t(`appCategory.${a.category}`) : '') },
          { key: 'system', title: t('dev.system'), card: 'badge', filter: 'select', value: (a) => (a.system ? t('dev.system') : '') },
        ]}
        actions={can('devices.command', id) || can('devices.install', id) ? [
          { label: t('inst.update'), button: true, hidden: (a) => !packaged(a) || !a.pkg?.available, onClick: (a) => send.mutate({ kind: 'package_update', payload: { manager: a.pkg!.manager, id: a.pkg!.id, name: a.pkg!.name } }) },
          { label: t('sw.installNow'), hidden: (a) => !can('devices.install', id) || !a.required?.source || ['installed', 'waiting', 'installing', 'too_old'].includes(a.required.state), onClick: (a) => install(a.required!) },
          { label: t('dev.suspend'), hidden: (a) => !can('devices.command', id) || !!a.missing || !!a.listed || !!a.own || !!a.wakes || a.state === 'suspended', onClick: (a) => send.mutate({ kind: 'suspend_app', payload: { package: a.package } }) },
          { label: t('dev.unsuspend'), hidden: (a) => !can('devices.command', id) || !!a.missing || !!a.listed || (!!a.own && a.state !== 'suspended'), onClick: (a) => send.mutate({ kind: 'unsuspend_app', payload: { package: a.package } }) },
          { label: t('dev.backup'), hidden: (a) => !backs || !!a.missing || !!a.own, onClick: (a) => send.mutate({ kind: 'backup_app', payload: { package: a.package } }) },
          { label: t('dev.uninstall'), color: 'red', hidden: (a) => !!a.missing || !!a.own || !(packaged(a) || (can('devices.command', id) && (!a.listed || a.pkg?.manager === 'manual'))), onClick: (a) => void remove(a) },
        ] : undefined}
      />
    </Stack>
  );
}
