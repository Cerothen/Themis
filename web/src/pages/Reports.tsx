import { Button, Group, MultiSelect, SegmentedControl, Select, Stack, Switch, Text, TextInput } from '@mantine/core';
import { useLocalStorage } from '@mantine/hooks';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { useCan } from '../api/hooks';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useMe, useRegistry } from '../api/hooks';
import { useList, useOptions, type Ent } from '../entities/rest';
import { valueText } from '../kit/KtSettingField';
import { useRegistryText } from '../lib/registryText';
import { info } from '../help/help';
import { AppField, useKnownApps } from '../kit/AppField';
import { KtTextInput } from '../kit/KtInput';
import { rules } from '../lib/validate';
import { AppName } from '../kit/AppName';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { KtPercent } from '../kit/KtPercent';
import { KtShares } from '../kit/KtShares';
import { useTriggerText } from '../entities/forms/triggers';
import { KtTimeline } from '../kit/KtTimeline';
import { useFormat } from '../lib/format';
import { linkParam } from '../lib/link';
import { aroundActivity, daysView, HUES, overlap, screenTimes, sessions, windowColors, type View } from '../lib/timeline';
import { ReplayModal, reported, useGamePackages } from './GamePlay';

/** A date as YYYY-MM-DD in a time zone. */
const day = (d: Date, timeZone: string) => new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).format(d);

/** Child and date range pickers shared by the history reports (default: today). */
function Ranged({ children }: { children: (q: Query) => ReactNode }) {
  const { t } = useTranslation();
  const can = useCan();
  const kids = useOptions('/children', (e) => can('reports.view', e.id));
  const [childId, setChild] = useState(() => linkParam('child'));
  const child = childId ?? kids[0]?.value;
  return (
    <Dates picker={<Select label={t('rep.child')} data={kids} value={child ?? null} onChange={setChild} allowDeselect={false} />}>
      {(days) => (child ? children({ childId: child, ...days }) : <Text c="dimmed">{t('common.empty')}</Text>)}
    </Dates>
  );
}

function Dates({ picker, children }: { picker: ReactNode; children: (days: Days) => ReactNode }) {
  const { t } = useTranslation();
  const tz = useMe().data?.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone;
  const [from, setFrom] = useState(() => day(new Date(), tz));
  const [to, setTo] = useState(() => day(new Date(), tz));
  return (
    <Stack>
      <Group align="flex-start" className="kt-row">
        {picker}
        <TextInput type="date" label={t('n.from')} value={from} onChange={(e) => setFrom(e.currentTarget.value)} />
        <TextInput type="date" label={t('n.to')} value={to} onChange={(e) => setTo(e.currentTarget.value)} />
      </Group>
      {children({ from, to, tz })}
    </Stack>
  );
}

type Days = { from: string; to: string; tz: string };
type Query = Days & { childId: string };

function Block({ title, children }: { title: string; children: ReactNode }) {
  return <KtFieldset legend={title}><div>{children}</div></KtFieldset>;
}

/** Screen time of one child, or of several added up. */
export function UsageReport() {
  const { t } = useTranslation();
  const can = useCan();
  const kids = useOptions('/children', (e) => can('reports.view', e.id));
  const [chosen, setChosen] = useState<string[] | null>(() => { const id = linkParam('child'); return id ? [id] : null; });
  const ids = chosen ?? kids.slice(0, 1).map((k) => k.value);
  return (
    <Dates picker={<MultiSelect label={t('rep.children')} data={kids} value={ids} onChange={setChosen} placeholder={ids.length ? undefined : t('rep.pickChildren')} clearable miw={220} maw={480} />}>
      {(days) => (ids.length ? <Usage query={{ childId: ids, ...days }} /> : <Text c="dimmed">{t('rep.pickChildren')}</Text>)}
    </Dates>
  );
}

function Usage({ query }: { query: Days & { childId: string[] } }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const [system, setSystem] = useLocalStorage({ key: 'report-usage-system', defaultValue: false });
  const q = useQuery({ queryKey: ['report-usage', query], queryFn: () => unwrap(api.GET('/api/v1/reports/usage', { params: { query } })) });
  const ledger = Object.entries(q.data?.ledger ?? {});
  const days = (q.data?.days ?? []).map((d) => ({ day: d.day, seconds: d.seconds - (system ? 0 : d.systemSeconds) })).filter((d) => d.seconds > 0);
  const apps = (q.data?.apps ?? []).filter((a) => system || !a.system);
  const sum = (rows: { seconds: number }[]) => rows.reduce((n, r) => n + r.seconds, 0);
  const all = sum(apps);
  const share = (seconds: number) => (all ? seconds / all : 0);
  return (
    <>
      <Switch label={t('rep.showSystem')} description={t('rep.showSystemHint')} checked={system} onChange={(e) => setSystem(e.currentTarget.checked)} />
      <AppTimes key={JSON.stringify(query)} query={query} system={system} />
      <Block title={t('rep.byDay')}>
        <KtDataTable report csvName="usage-by-day" loading={q.isLoading} rows={days} id={(r) => r.day} columns={[
          { key: 'day', title: t('rep.day'), card: 'title', filter: 'text', value: (r) => r.day, total: () => t('rep.total') },
          { key: 'seconds', title: t('rep.screenTime'), card: 'kv', value: (r) => r.seconds, render: (r) => fmt.duration(r.seconds), total: (rows) => fmt.duration(sum(rows)) },
        ]} />
      </Block>
      <Block title={t('rep.byApp')}>
        <KtDataTable report csvName="usage-by-app" loading={q.isLoading} rows={apps} id={(r) => r.package} startSort={{ key: 'seconds', direction: 'desc' }} columns={[
          { key: 'label', title: t('rep.app'), card: 'title', filter: 'text', search: (r) => `${r.label}\n${r.package}`, value: (r) => r.label || r.package, render: (r) => <AppName id={r.package} label={r.label} />, total: () => t('rep.total') },
          { key: 'category', title: t('f.category'), card: 'kv', filter: 'select', value: (r) => (r.category ? t(`appCategory.${r.category}`) : '') },
          { key: 'package', title: t('req.packageName'), card: 'kv', value: (r) => r.package },
          { key: 'seconds', title: t('rep.screenTime'), card: 'kv', value: (r) => r.seconds, render: (r) => fmt.duration(r.seconds), total: (rows) => fmt.duration(sum(rows)) },
          { key: 'share', title: t('rep.share'), card: 'kv', width: 220, value: (r) => Math.round(1000 * share(r.seconds)) / 10, render: (r) => <KtPercent part={share(r.seconds)} />, total: (rows) => <KtPercent part={share(sum(rows))} bar={false} /> },
        ]} />
      </Block>
      {ledger.length > 0 && (
        <Block title={t('rep.time')}>
          {ledger.map(([k, v]) => <Group key={k} gap="xs"><Text size="sm" c="dimmed" w={140}>{t(`rep.kind.${k}`)}</Text><Text size="sm">{fmt.duration(v)}</Text></Group>)}
        </Block>
      )}
    </>
  );
}

/** The bars of policies that apply always, and of those with a trigger. */
const POLICY = ['#66788f', '#7048e8'];

/** Which app was open when, and which of that used the child's time. */
function AppTimes({ query, system }: { query: Days & { childId: string[] }; system: boolean }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const kids = useOptions('/children');
  const range = useMemo(() => daysView(query.from, query.to, query.tz), [query]);
  const [chosen, setView] = useState<View | null>(null);
  const trigger = useTriggerText();
  const q = useQuery({ queryKey: ['report-app-times', query], queryFn: () => unwrap(api.GET('/api/v1/reports/app-times', { params: { query } })) });
  const { spans, lanes, legend, labels, devices, start } = useMemo(() => {
    const all = q.data?.times ?? [];
    const times = all.filter((x) => system || !x.system);
    const labels = new Map(times.map((x) => [x.package, x.label || x.package]));
    const devices = new Map(times.map((x) => [x.deviceId, x.device || t('rep.device')]));
    // What began before the first day or goes on after the last one is cut there.
    const cut = <T extends { start: string; end: string }>(list: T[]) => list.map((x) => ({ ...x, start: Math.max(range[0], Date.parse(x.start)), end: Math.min(range[1], Date.parse(x.end)) })).filter((x) => x.end > x.start);
    const spans = cut(times);
    const kid = (id: string) => kids.find((k) => k.value === id)?.label ?? '';
    const by = new Map<string, typeof spans>();
    for (const s of spans) { const key = `${s.childId}|${s.deviceId}`; const list = by.get(key); if (list) list.push(s); else by.set(key, [s]); }
    // What the rules were, the screen also in parts of the system.
    const on = cut(all), windows = cut(q.data?.windows ?? []), policies = cut(q.data?.policies ?? []);
    const color = windowColors(windows);
    const of = <T extends { childId: string; deviceId: string }>(key: string, list: T[]) => list.filter((x) => `${x.childId}|${x.deviceId}` === key);
    const windowName = (w: (typeof windows)[number]) => (w.ref.startsWith('outside/') ? t('rep.outsideWindows') : w.ref.startsWith('temp/') ? t('rep.tempWindow') : w.name || t('rep.schedule'));
    const bars = (key: string) => {
      const mine = of(key, policies);
      const ids = [...new Map([...mine].sort((a, b) => a.position - b.position).map((p) => [p.policyId, 0])).keys()];
      return [
        { key: 'windows', pieces: of(key, windows).map((w) => ({ start: w.start, end: w.end, name: windowName(w), color: color(w), lines: [t(`kid.mode.${w.mode}`)] })) },
        ...ids.map((id) => ({ key: id, pieces: mine.filter((p) => p.policyId === id).map((p) => ({
          start: p.start, end: p.end, name: p.name || t('rep.policy'), color: POLICY[p.triggered ? 1 : 0],
          lines: [!p.triggered ? t('rep.policyAlways') : p.triggers?.length ? t('rep.policyBecause', { what: p.triggers.map((x) => (x.name ? trigger(x) : t(`trg.kind.${x.kind}`))).join(', ') }) : t('rep.policyUnknown')],
        })) })),
      ].filter((b) => b.pieces.length);
    };
    const lanes = [...by].map(([key, list]) => ({
      key, spans: list, screen: screenTimes(of(key, on)), bars: bars(key), name: query.childId.length > 1 ? `${kid(list[0].childId)} · ${devices.get(list[0].deviceId)}` : devices.get(list[0].deviceId)!,
    })).sort((a, b) => a.name.localeCompare(b.name));
    const legend = [
      ...(['no_access', 'time_limited', 'unlimited', 'pause'] as const).filter((m) => windows.some((w) => w.mode === m)).map((m) => ({ name: t(`kid.mode.${m}`), color: HUES[m][0] })),
      ...[t('rep.policy'), t('rep.policyTriggered')].map((name, i) => ({ name, color: POLICY[i] })).filter((_, i) => policies.some((p) => p.triggered === !!i)),
    ];
    return { spans, lanes, legend, labels, devices, start: aroundActivity(spans, range) };
  }, [q.data, system, range, kids, query, t]);
  const view = chosen ?? start;
  const rows = useMemo(() => sessions(spans).filter((s) => overlap([s.start, s.end], view)).map((s) => ({ ...s, name: labels.get(s.package) ?? s.package, seconds: Math.round((s.end - s.start) / 1000), counted: Math.round(s.countedMs / 1000) })), [spans, view, labels]);
  const one = query.from === query.to;
  const when = (n: number) => (one ? fmt.timeExact : fmt.dateTimeExact)(new Date(n));
  const sum = (n: number[]) => fmt.exact(n.reduce((a, b) => a + b, 0));
  if (q.isError) return <Text c="red">{errorText(q.error)}</Text>;
  return (
    <Block title={t('rep.timeline')}>
      {!q.isLoading && lanes.length === 0 ? <Text size="sm" c="dimmed">{t('rep.noTimes')}</Text> : (
        <Stack>
          {q.data?.more && <Text size="sm" c="orange">{t('rep.moreTimes')}</Text>}
          {lanes.length > 0 && <KtTimeline lanes={lanes} legend={legend} range={range} view={view} onView={setView} label={(p) => labels.get(p) ?? p} tz={query.tz} />}
          <KtDataTable report csvName="app-times" loading={q.isLoading} rows={rows} id={(r) => `${r.childId}|${r.deviceId}|${r.start}|${r.package}`} startSort={{ key: 'start', direction: 'desc' }} columns={[
            { key: 'app', title: t('rep.app'), card: 'title', filter: 'text', search: (r) => `${r.name}\n${r.package}`, value: (r) => r.name, render: (r) => <AppName id={r.package} label={r.name} />, total: () => t('rep.total') },
            { key: 'start', title: t('rep.opened'), card: 'kv', value: (r) => new Date(r.start).toISOString(), render: (r) => when(r.start) },
            { key: 'end', title: t('rep.closed'), card: 'kv', value: (r) => new Date(r.end).toISOString(), render: (r) => when(r.end) },
            { key: 'seconds', title: t('rep.length'), card: 'kv', value: (r) => r.seconds, render: (r) => fmt.exact(r.seconds), total: (x) => sum(x.map((r) => r.seconds)) },
            { key: 'counted', title: t('rep.countedTime'), card: 'kv', value: (r) => r.counted, render: (r) => (r.counted ? fmt.exact(r.counted) : '–'), total: (x) => sum(x.map((r) => r.counted)) },
            ...(query.childId.length > 1 ? [{ key: 'child', title: t('rep.child'), card: 'kv' as const, filter: 'select' as const, value: (r: (typeof rows)[number]) => kids.find((k) => k.value === r.childId)?.label ?? '' }] : []),
            ...(devices.size > 1 ? [{ key: 'device', title: t('rep.device'), card: 'kv' as const, filter: 'select' as const, value: (r: (typeof rows)[number]) => devices.get(r.deviceId) ?? '' }] : []),
          ]} />
        </Stack>
      )}
    </Block>
  );
}

function Activity({ query }: { query: Query }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const q = useQuery({ queryKey: ['report-activity', query], queryFn: () => unwrap(api.GET('/api/v1/reports/activity', { params: { query } })) });
  return (
    <>
      <Block title={t('rep.websites')}>
        <KtDataTable report csvName="domains" loading={q.isLoading} rows={q.data?.domains ?? []} id={(r) => r.domain} startSort={{ key: 'queries', direction: 'desc' }} columns={[
          { key: 'domain', title: t('rep.domain'), card: 'title', filter: 'text', value: (r) => r.domain },
          { key: 'queries', title: t('rep.lookups'), card: 'kv', value: (r) => r.queries },
          { key: 'blocked', title: t('rep.blocked'), card: 'kv', value: (r) => r.blocked },
        ]} />
      </Block>
      <Block title={t('rep.pages')}>
        <KtDataTable report csvName="pages" loading={q.isLoading} rows={q.data?.visits ?? []} id={(r) => r.at + r.url} startSort={{ key: 'at', direction: 'desc' }} columns={[
          { key: 'at', title: t('f.when'), card: 'kv', value: (r) => r.at, render: (r) => fmt.dateTime(r.at) },
          { key: 'url', title: t('rep.page'), card: 'title', filter: 'text', value: (r) => r.url, render: (r) => <Text size="sm" style={{ wordBreak: 'break-all' }}>{r.url}</Text> },
        ]} />
      </Block>
      <Block title={t('rep.calls')}>
        <KtDataTable report csvName="calls" loading={q.isLoading} rows={q.data?.calls ?? []} id={(r) => r.startedAt + r.number} startSort={{ key: 'startedAt', direction: 'desc' }} columns={[
          { key: 'startedAt', title: t('f.when'), card: 'kv', value: (r) => r.startedAt, render: (r) => fmt.dateTime(r.startedAt) },
          { key: 'number', title: t('rep.number'), card: 'title', filter: 'text', value: (r) => r.number },
          { key: 'direction', title: t('rep.direction'), card: 'badge', filter: 'select', value: (r) => t(`rep.dir.${r.direction}`) },
          { key: 'seconds', title: t('rep.length'), card: 'kv', value: (r) => r.seconds, render: (r) => fmt.duration(r.seconds) },
        ]} />
      </Block>
    </>
  );
}

function Learning({ query }: { query: Query }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const [replay, setReplay] = useState<Schemas['GamesSession'] | null>(null);
  const games = new Map((useList<Ent>('/games').data ?? []).map((g) => [String(g.key), g.name]));
  const name = (key: string) => games.get(key) ?? key;
  const packages = useGamePackages().data;
  const keyOf = (id: string) => packages?.find((g) => g.id === id)?.key ?? id;
  const [rounds, setRounds] = useLocalStorage<'all' | 'earning' | 'free'>({ key: 'report-learning-rounds', defaultValue: 'all' });
  const q = useQuery({ queryKey: ['report-learning', query, rounds], queryFn: () => unwrap(api.GET('/api/v1/reports/learning', { params: { query: { ...query, rounds } } })) });
  const counts = <T extends { correct: number; wrong: number; skipped: number }>() => [
    { key: 'correct', title: t('rep.correct'), card: 'kv' as const, value: (r: T) => r.correct },
    { key: 'wrong', title: t('rep.wrong'), card: 'kv' as const, value: (r: T) => r.wrong },
    { key: 'skipped', title: t('rep.skipped'), card: 'kv' as const, value: (r: T) => r.skipped },
  ];
  return (
    <>
      <SegmentedControl aria-label={t('rep.show')} value={rounds} onChange={(v) => setRounds(v as typeof rounds)} data={(['all', 'earning', 'free'] as const).map((v) => ({ value: v, label: t(`rep.showRounds.${v}`) }))} style={{ alignSelf: 'flex-start' }} />
      <Block title={t('rep.byDay')}>
        <KtDataTable report csvName="learning-by-day" loading={q.isLoading} rows={q.data?.days ?? []} id={(r) => r.day} columns={[
          { key: 'day', title: t('rep.day'), card: 'title', filter: 'text', value: (r) => r.day },
          ...counts(),
          { key: 'creditedSeconds', title: t('rep.earned'), card: 'kv', value: (r) => r.creditedSeconds, render: (r) => fmt.duration(r.creditedSeconds) },
        ]} />
      </Block>
      <Block title={t('rep.byType')}>
        <KtDataTable report csvName="learning-by-type" loading={q.isLoading} rows={q.data?.types ?? []} id={(r) => r.type} columns={[
          { key: 'type', title: t('rep.type'), card: 'title', filter: 'text', value: (r) => name(r.type) },
          ...counts(),
          { key: 'shares', title: t('rep.shares'), card: 'kv', width: 260, value: (r) => Math.round((100 * r.correct) / Math.max(1, r.correct + r.wrong + r.skipped)), render: (r) => (
            <KtShares parts={[{ label: t('rep.correct'), count: r.correct, color: 'var(--mantine-color-green-8)' }, { label: t('rep.wrong'), count: r.wrong, color: 'var(--mantine-color-red-8)' }, { label: t('rep.skipped'), count: r.skipped, color: 'var(--mantine-color-blue-7)' }]} />
          ) },
        ]} />
      </Block>
      <Block title={t('rep.rounds')}>
        <KtDataTable report csvName="rounds" loading={q.isLoading} rows={(q.data?.rounds ?? []).map((r) => ({ ...r, ...reported(r) }))} id={(r) => r.id} onOpen={setReplay} openLabel={t('cg.replay')} startSort={{ key: 'playedAt', direction: 'desc' }} columns={[
          { key: 'playedAt', title: t('f.when'), card: 'kv', value: (r) => r.playedAt, render: (r) => fmt.dateTime(r.playedAt) },
          { key: 'game', title: t('rep.type'), card: 'title', filter: 'select', value: (r) => name(keyOf(r.gameId)) },
          { key: 'grade', title: t('f.grade'), card: 'kv', filter: 'select', value: (r) => r.grade },
          { key: 'prompt', title: t('cg.task'), card: 'kv', filter: 'text', value: (r) => r.prompt ?? '' },
          { key: 'given', title: t('cg.given'), card: 'kv', value: (r) => r.given ?? '' },
          { key: 'answer', title: t('cg.answer'), card: 'kv', value: (r) => r.answer ?? '' },
          { key: 'result', title: t('cg.result'), card: 'badge', filter: 'select', value: (r) => (r.revoked ? t('rep.revoked') : r.skipped && r.telemetry?.crash ? t('rep.crashed') : t(r.skipped ? 'rep.skipped' : r.passed ? 'rep.correct' : 'rep.wrong')) },
          { key: 'awarded', title: t('rep.earned'), card: 'kv', value: (r) => (r.revoked ? 0 : r.awardedSeconds ?? 0), render: (r) => (r.arcade ? t('rep.freeTime') : fmt.duration(r.revoked ? 0 : r.awardedSeconds ?? 0)) },
        ]} />
      </Block>
      <ReplayModal round={replay} onClose={() => setReplay(null)} />
    </>
  );
}

export const ActivityReport = () => <Ranged>{(q) => <Activity query={q} />}</Ranged>;
export const LearningReport = () => <Ranged>{(q) => <Learning query={q} />}</Ranged>;

/** Reports > Policy: what would apply to a child on a device at a given time. */
export function PolicyReport() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const kids = useOptions('/children');
  const devices = useOptions('/devices');
  const known = useKnownApps();
  const [f, setF] = useState({ deviceId: '', childId: '', at: '', app: '', domain: '', number: '', ssid: '', active: 'now' });
  const triggered = useOptions('/policies', (e) => !!e.triggers);
  const set = (k: keyof typeof f) => (v: string) => setF((x) => ({ ...x, [k]: v }));
  const run = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/preview', { body: {
      deviceId: f.deviceId, childId: f.childId || undefined, at: f.at ? new Date(f.at).toISOString() : undefined,
      app: f.app || undefined, domain: f.domain || undefined, number: f.number || undefined, ssid: f.ssid || undefined,
      active: f.active === 'now' ? undefined : f.active === 'none' ? [] : [f.active],
    } })),
  });
  const r = run.data;
  const reg = useRegistry().data;
  const word = useRegistryText();
  const settings = Object.entries(r?.effective.settings ?? {}).map(([id, v]) => {
    const s = reg?.settings?.find((x) => x.key === id);
    return { id, name: s ? word(s.name) : id, value: valueText(s, v.value, t, word), from: v.source.policyName };
  });
  return (
    <Stack>
      <Group align="flex-start" className="kt-row">
        <Select label={t('rep.device')} data={devices} value={f.deviceId || null} onChange={(v) => set('deviceId')(v ?? '')} />
        <Select label={t('rep.child')} data={kids} value={f.childId || null} onChange={(v) => set('childId')(v ?? '')} clearable />
        {triggered.length > 0 && <Select {...info('testActive', t('rep.triggered'))} data={[{ value: 'now', label: t('rep.asNow') }, { value: 'none', label: t('rep.noneMet') }, ...triggered]} value={f.active} allowDeselect={false} onChange={(v) => set('active')(v ?? 'now')} />}
        <TextInput type="datetime-local" {...info('testAt', t('rep.at'))} value={f.at} onChange={(e) => set('at')(e.currentTarget.value)} />
      </Group>
      <Group align="flex-start" className="kt-row">
        <AppField {...info('testApp', t('rep.app'))} known={known} value={f.app} onChange={set('app')} />
        <KtTextInput rule={rules.domain} {...info('domain', t('rep.domain'))} value={f.domain} onChange={(e) => set('domain')(e.currentTarget.value)} />
        <KtTextInput rule={rules.phone} {...info('phone', t('rep.number'))} value={f.number} onChange={(e) => set('number')(e.currentTarget.value)} />
        <KtTextInput rule={rules.ssid} {...info('ssid', t('rep.network'))} value={f.ssid} onChange={(e) => set('ssid')(e.currentTarget.value)} />
        <Button disabled={!f.deviceId || !!rules.domain(f.domain) || !!rules.phone(f.number) || !!rules.ssid(f.ssid)} loading={run.isPending} onClick={() => run.mutate()}>{t('rep.check')}</Button>
      </Group>
      {run.isError && <Text c="red">{errorText(run.error)}</Text>}
      {r && (
        <>
          <Block title={t('rep.window')}>
            {r.window ? (
              <Text size="sm">{t(`rep.mode.${r.window.mode}`)} · {fmt.dateTime(r.window.start)} – {fmt.dateTime(r.window.end)}{r.window.limitMinutes ? ` · ${t('rep.limit', { n: r.window.limitMinutes })}` : ''}{r.window.source ? ` · ${r.window.source.policyName}` : ''}</Text>
            ) : <Text size="sm" c="dimmed">{t('rep.noWindow')}</Text>}
          </Block>
          {(r.effective.waiting ?? []).length > 0 && <Text size="sm"><b>{t('rep.waiting')}</b> {(r.effective.waiting ?? []).map((x) => x.policyName).join(', ')}</Text>}
          {Object.keys(r.tests ?? {}).length > 0 && (
            <Block title={t('rep.tests')}>
              {Object.entries(r.tests ?? {}).map(([k, m]) => (
                <Text key={k} size="sm">{t(`rep.test.${k}`)}: {m.allowed ? t('rep.allowed') : t('rep.blockedResult')} · {m.reason}</Text>
              ))}
            </Block>
          )}
          <Block title={t('rep.settings')}>
            <KtDataTable report rows={settings} id={(x) => x.id} columns={[
              { key: 'id', title: t('rep.setting'), card: 'title', filter: 'text', value: (x) => x.name },
              { key: 'value', title: t('rep.value'), card: 'kv', value: (x) => x.value },
              { key: 'from', title: t('rep.source'), card: 'badge', filter: 'select', value: (x) => x.from },
            ]} />
          </Block>
          <Block title={t('rep.notApplied')}>
            <KtDataTable report rows={r.notApplied ?? []} id={(x) => x.what + x.feature + x.reason} columns={[
              { key: 'what', title: t('rep.setting'), card: 'title', filter: 'text', value: (x) => x.what },
              { key: 'reason', title: t('rep.reason'), card: 'kv', filter: 'select', value: (x) => t(`rep.why.${x.reason}`) },
            ]} />
          </Block>
        </>
      )}
    </Stack>
  );
}
