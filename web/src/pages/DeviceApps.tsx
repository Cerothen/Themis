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
import { useFormat } from '../lib/format';
import { newerSoftware, softwareKey, softwareQuery, titled, type Software } from '../lib/software';
import { appStoreId, playId } from '../lib/stores';
import { needed, rules } from '../lib/validate';
import { ended, failed, sendCommand, useAnswer } from './DeviceWindow';
import './SoftwareEditor';

type ManagerId = 'winget' | 'chocolatey' | 'unigetui';
type Source = 'file' | 'play' | 'appstore' | 'managers';
interface Manager { id: ManagerId; installed: boolean; error?: string }
interface Package { manager: ManagerId; id: string; name: string; version?: string; available?: string }
type Command = Schemas['Command'];

/** Product names, the same in every language. */
const MANAGERS: Record<ManagerId, string> = { winget: 'winget', chocolatey: 'Chocolatey', unigetui: 'UniGetUI' };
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
    refetchInterval: (q) => (q.state.data?.some((c) => JOBS.includes(c.kind) && !ended(c.status)) ? 3000 : 15_000),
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
  return { commands: list, send };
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

/** winget, Chocolatey and UniGetUI on a Windows computer: what they have installed, search, updates, and their own setup. */
function Managers({ id, jobs }: { id: string; jobs: Jobs }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const can = useCan()('devices.install', id);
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
  const sources = (SOURCES[os] ?? []).filter((s) => s === 'managers' || can('devices.install', id));
  const [chosen, setChosen] = useState<Source>(sources[0]);
  if (!sources.length) return null;
  return (
    <KtFieldset legend={t('inst.title')}>
      <Stack gap="sm">
        {sources.length > 1 && <SegmentedControl aria-label={t('inst.title')} data={sources.map((s) => ({ value: s, label: t(`inst.from.${s}`) }))} value={chosen} onChange={(v) => setChosen(v as Source)} style={{ alignSelf: 'flex-start' }} />}
        {chosen === 'file' && <Library os={os} jobs={jobs} />}
        {(chosen === 'play' || chosen === 'appstore') && <Store source={chosen} jobs={jobs} />}
        {chosen === 'managers' && <Managers id={id} jobs={jobs} />}
      </Stack>
    </KtFieldset>
  );
}

type Installed = Schemas['DevicesInstalledApp'];
type Required = Schemas['RequiredApp'];
/** An app of the device, one that its software groups ask for, or both. */
interface AppRow extends Installed { required?: Required; missing?: boolean }

/** The apps on the device, and after them those its groups ask for that are not on it. */
function merged(installed: Installed[], required: Required[], all: boolean): AppRow[] {
  const by = new Map(required.map((r) => [r.package.toLowerCase(), r]));
  const here = new Set(installed.map((a) => a.package.toLowerCase()));
  const missing = required.filter((r) => !here.has(r.package.toLowerCase()) && !r.installedVersion && !['installed', 'outdated'].includes(r.state));
  return [
    ...missing.map((r) => ({ package: r.package, label: r.name, launchable: true, system: false, required: r, missing: true })),
    ...installed.filter((a) => all || a.launchable || by.has(a.package.toLowerCase())).map((a) => ({ ...a, required: by.get(a.package.toLowerCase()) })),
  ];
}

/** Installed apps with what holds them back, those that should be installed, and ways to add, suspend or remove them. */
export function DeviceAppsPanel({ id, os, groups }: { id: string; os: string; /** Where the software groups of the device are chosen. */ groups?: ReactNode }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const confirm = useConfirm();
  const jobs = useJobs(id);
  const { send } = jobs;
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
  const rows = useMemo(() => merged(q.data ?? [], required, all), [q.data, required, all]);
  const remove = async (a: AppRow) => {
    const name = a.label || a.package;
    const body = [a.wakes ? t('dev.wakeAppRemove', { name }) : name, a.required && t('sw.comesBack', { groups: a.required.groups?.join(', ') })].filter(Boolean).join(' ');
    if (await confirm({ title: t('dev.uninstall'), body, confirmLabel: t('dev.uninstall'), danger: true })) send.mutate({ kind: 'uninstall_app', payload: { package: a.package } });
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
      <InstallCard id={id} os={os} jobs={jobs} />
      {groups}
      <Switch label={t('dev.backgroundApps')} checked={all} onChange={(e) => setAll(e.currentTarget.checked)} />
      <KtDataTable
        rows={rows}
        id={(a) => a.package}
        loading={q.isLoading}
        first={(a) => !!a.missing}
        columns={[
          { key: 'label', title: t('f.name'), card: 'title', filter: 'text', width: 200, search: (a) => `${a.label}\n${a.package}`, value: (a) => a.label || a.package, render: (a) => <AppName id={a.package} label={a.label} /> },
          { key: 'state', title: t('dev.tab.status'), card: 'badge', filter: 'select', width: 190, value: state, render: (a) => <Stack gap={2} align="flex-start">{badge(a)}{why(a.required) && <Text size="xs" c="dimmed">{why(a.required)}</Text>}</Stack> },
          ...(required.length ? [{ key: 'groups', title: t('sw.groupColumn'), card: 'kv' as const, filter: 'text' as const, value: (a: AppRow) => a.required?.groups?.join(', ') ?? '' }] : []),
          { key: 'package', title: t('f.packageName'), card: 'kv', filter: 'text', value: (a) => a.package },
          { key: 'version', title: t('ops.version'), card: 'kv', value: (a) => a.version ?? '' },
          ...(backs ? [{ key: 'saved', title: t('dev.onServer'), card: 'kv' as const, value: (a: AppRow) => saved.get(a.package)?.version ?? '' }] : []),
          { key: 'category', title: t('f.category'), card: 'kv', filter: 'select', value: (a) => (a.category ? t(`appCategory.${a.category}`) : '') },
          { key: 'system', title: t('dev.system'), card: 'badge', filter: 'select', value: (a) => (a.system ? t('dev.system') : '') },
        ]}
        actions={can('devices.command', id) || can('devices.install', id) ? [
          { label: t('sw.installNow'), hidden: (a) => !can('devices.install', id) || !a.required?.source || ['installed', 'waiting', 'installing', 'too_old'].includes(a.required.state), onClick: (a) => install(a.required!) },
          { label: t('dev.suspend'), hidden: (a) => !can('devices.command', id) || !!a.missing || !!a.own || !!a.wakes || a.state === 'suspended', onClick: (a) => send.mutate({ kind: 'suspend_app', payload: { package: a.package } }) },
          { label: t('dev.unsuspend'), hidden: (a) => !can('devices.command', id) || !!a.missing || (!!a.own && a.state !== 'suspended'), onClick: (a) => send.mutate({ kind: 'unsuspend_app', payload: { package: a.package } }) },
          { label: t('dev.backup'), hidden: (a) => !backs || !!a.missing || !!a.own, onClick: (a) => send.mutate({ kind: 'backup_app', payload: { package: a.package } }) },
          { label: t('dev.uninstall'), color: 'red', hidden: (a) => !can('devices.command', id) || !!a.missing || !!a.own, onClick: (a) => void remove(a) },
        ] : undefined}
      />
    </Stack>
  );
}
