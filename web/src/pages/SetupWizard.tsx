import { Alert, Button, Card, Checkbox, Group, List, Loader, NumberInput, Progress, Radio, SegmentedControl, Select, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconCheck } from '@tabler/icons-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { ApiError, errorText } from '../api/errors';
import { change, locked } from '../entities/change';
import { API, rest, useList, type Ent } from '../entities/rest';
import { info } from '../help/help';
import { KtFieldset } from '../kit/KtFieldset';
import { KtTextInput } from '../kit/KtInput';
import { needed, rules } from '../lib/validate';
import { DeviceWays } from './AddDevice';
import type { SetupNow } from './Setup';

type Window = Schemas['Window'];
type Step = 'start' | 'child' | 'time' | 'apps' | 'device' | 'done';
const EXAMPLES: Step[] = ['child', 'time', 'apps', 'device', 'done'];
const BLANK: Step[] = ['apps', 'device', 'done'];
/** The starter templates for a child, by age. */
const AGES = ['little-kids', 'middle-kids', 'teens'] as const;
const GRADES = ['JK', 'SK', '1', '2', '3', '4', '5', '6', '7', '8'];
const ageOf = (grade: string): string => { const i = GRADES.indexOf(grade); return i < 0 ? '' : i < 4 ? 'little-kids' : i < 8 ? 'middle-kids' : 'teens'; };
const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });

/** The first setup of a server, step by step. */
export default function Wizard({ now, finish, finishing }: { now: SetupNow; finish: () => void; finishing: boolean }) {
  const { t } = useTranslation();
  const { setup, children, apps, devices } = now;
  const first = (examples: boolean): Step => (examples && !children.length ? 'child' : !apps.length ? 'apps' : !devices.length ? 'device' : 'done');
  const [step, setStep] = useState<Step>(() => (setup!.state === 'new' ? 'start' : first(!!setup!.examples)));
  const [age, setAge] = useState('');
  const steps = setup!.examples ? EXAMPLES : BLANK;
  const at = steps.indexOf(step);
  const next = () => setStep(steps[at + 1]);
  // Without examples nothing has been made yet, so the first choice can be changed.
  const back = at > 0 ? () => setStep(steps[at - 1]) : setup!.examples ? undefined : () => setStep('start');
  return (
    <Stack>
      {at >= 0 && (
        <div>
          <Text size="xs" c="dimmed" mb={4}>{t('setup.step', { n: at + 1, all: steps.length })}</Text>
          <Progress size="sm" value={((at + 1) / steps.length) * 100} aria-label={t('setup.step', { n: at + 1, all: steps.length })} />
        </div>
      )}
      {step !== 'start' && <Title order={3}>{t(`setup.${step}.title`)}</Title>}
      {step === 'start' && <Start onExamples={() => setStep('child')} onBlank={() => setStep('apps')} />}
      {step === 'child' && <ChildStep now={now} onDone={(a) => { setAge(a); setStep('time'); }} onSkip={() => setStep(children.length ? 'time' : 'apps')} />}
      {step === 'time' && <TimeStep now={now} age={age} back={back} next={next} another={() => setStep('child')} />}
      {step === 'apps' && <AppsStep now={now} back={back} next={next} />}
      {step === 'device' && <DeviceStep now={now} back={back} next={next} toApps={() => setStep('apps')} />}
      {step === 'done' && <DoneStep now={now} back={back} finish={finish} finishing={finishing} />}
    </Stack>
  );
}

function Feet({ back, children }: { back?: () => void; children: ReactNode }) {
  const { t } = useTranslation();
  return <Group justify="space-between">{back ? <Button variant="default" onClick={back}>{t('common.back')}</Button> : <span />}<Group gap="xs">{children}</Group></Group>;
}

/** With examples or without. */
function Start({ onExamples, onBlank }: { onExamples: () => void; onBlank: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const make = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/setup/examples')),
    onSuccess: async (s) => { await qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'setup' }); qc.setQueryData(['setup'], s); onExamples(); },
    onError: failed,
  });
  return (
    <Stack>
      <Text>{t('setup.start.intro')}</Text>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <Card withBorder>
          <Stack justify="space-between" h="100%">
            <div>
              <Text fw={600}>{t('setup.start.examples')}</Text>
              <Text size="sm" c="dimmed" mb="xs">{t('setup.start.examplesText')}</Text>
              <List size="sm" spacing={4}>{(['policies', 'car', 'child', 'chores'] as const).map((k) => <List.Item key={k}>{t(`setup.start.has.${k}`)}</List.Item>)}</List>
            </div>
            <Button loading={make.isPending} onClick={() => make.mutate()}>{t('setup.start.examples')}</Button>
          </Stack>
        </Card>
        <Card withBorder>
          <Stack justify="space-between" h="100%">
            <div>
              <Text fw={600}>{t('setup.start.blank')}</Text>
              <Text size="sm" c="dimmed">{t('setup.start.blankText')}</Text>
            </div>
            <Button variant="default" disabled={make.isPending} onClick={onBlank}>{t('setup.start.blank')}</Button>
          </Stack>
        </Card>
      </SimpleGrid>
      <Text size="xs" c="dimmed">{t('setup.start.later')}</Text>
    </Stack>
  );
}

/** The policies the setup made for each age, as far as they are still there. */
function useAges({ setup }: SetupNow) {
  const policies = useList<Ent>('/policies').data;
  return AGES.flatMap((age) => { const p = policies?.find((x) => x.id === setup?.examples?.policies[age]); return p ? [{ age, id: p.id, name: p.name, note: String(p.note ?? '') }] : []; });
}

function ChildStep({ now, onDone, onSkip }: { now: SetupNow; onDone: (age: string) => void; onSkip: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const ages = useAges(now);
  const [name, setName] = useState('');
  const [grade, setGrade] = useState<string | null>(null);
  const [picked, setPicked] = useState('');
  const age = picked || ageOf(grade ?? '');
  const policy = ages.find((a) => a.age === age);
  /** Set once the child exists, so that a second try after an error makes no second one. */
  const made = useRef('');
  const add = useMutation({
    mutationFn: async () => {
      made.current ||= (await rest<Ent>('POST', `${API}/children`, { name: name.trim(), grade: grade ?? '', arcade: [], avatarKind: 'symbol', avatarSymbol: '', reducedMotion: false, colorblindMode: false, highContrast: false })).id;
      const id = made.current;
      if (policy) await locked('child', id, () => rest('PUT', `${API}/children/${id}/policies`, { policyIds: [policy.id] }));
      // Teens earn with chores, so they need some.
      if (age === 'teens') for (const c of now.setup!.examples?.choreIds ?? []) await change('chore', '/chores', c, (was) => ({ children: [...((was.children as { childId: string }[] | null) ?? []).filter((x) => x.childId !== id), { childId: id }] }));
    },
    onSuccess: async () => { await qc.invalidateQueries(); onDone(age); },
    onError: failed,
  });
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('setup.child.intro')}</Text>
      {now.children.length > 0 && <Text size="sm">{t('setup.child.have', { names: now.children.map((c) => c.name).join(', ') })}</Text>}
      <SimpleGrid cols={{ base: 1, xs: 2 }}>
        <KtTextInput rule={needed()} label={t('f.name')} data-autofocus value={name} maxLength={120} onChange={(e) => setName(e.currentTarget.value)} />
        <Select label={t('f.grade')} description={t('setup.child.gradeHint')} inputWrapperOrder={['label', 'input', 'description', 'error']} data={GRADES} value={grade} clearable onChange={(g) => { setGrade(g); setPicked(''); }} />
      </SimpleGrid>
      {ages.length > 0 && (
        <Radio.Group label={t('setup.child.rules')} description={t('setup.child.rulesHint')} value={age} onChange={setPicked}>
          <Stack gap="xs" mt="xs">
            {ages.map((a) => (
              <Radio.Card key={a.age} value={a.age} p="sm" radius="md">
                <Group wrap="nowrap" align="flex-start">
                  <Radio.Indicator />
                  <div><Text fw={600} size="sm">{a.name}</Text><Text size="xs" c="dimmed">{a.note}</Text></div>
                </Group>
              </Radio.Card>
            ))}
          </Stack>
        </Radio.Group>
      )}
      <Feet>
        <Button variant="default" disabled={add.isPending} onClick={onSkip}>{t('setup.skip')}</Button>
        <Button disabled={!name.trim() || (ages.length > 0 && !policy)} loading={add.isPending} onClick={() => add.mutate()}>{t('setup.child.add')}</Button>
      </Feet>
    </Stack>
  );
}

const DAY = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'] as const;
/** The days of a window in words; days in a row as from – to. */
function useDays() {
  const { t } = useTranslation();
  return (mask: number) => {
    const runs: number[][] = [];
    DAY.forEach((_, i) => { if (mask & (1 << i)) { const last = runs.at(-1); if (last?.at(-1) === i - 1) last.push(i); else runs.push([i]); } });
    return runs.map((r) => (r.length > 1 ? `${t(`day.${DAY[r[0]]}`)} – ${t(`day.${DAY[r.at(-1)!]}`)}` : t(`day.${DAY[r[0]]}`))).join(', ');
  };
}

/** Minutes a day for one of the ages, and the car's Wi-Fi. */
function TimeStep({ now, age, back, next, another }: { now: SetupNow; age: string; back?: () => void; next: () => void; another: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const days = useDays();
  const ages = useAges(now);
  const [shown, setShown] = useState(age || 'little-kids');
  const car = now.setup!.examples?.policies['in-the-car'];
  const [wifi, setWifi] = useState('');
  /** Minutes by schedule and window, where they were changed. */
  const [minutes, setMinutes] = useState<Record<string, Record<number, number>>>({});
  const id = ages.find((a) => a.age === shown)?.id;
  const schedule = useQuery({
    queryKey: ['setup-schedule', id], enabled: !!id,
    queryFn: async () => {
      const p = await rest<Ent>('GET', `${API}/policies/${id}`);
      const s = (p.items as { scheduleId?: string }[] | null)?.find((x) => x.scheduleId)?.scheduleId;
      return s ? rest<Ent>('GET', `${API}/schedules/${s}`) : null;
    },
  }).data;
  const windows = ((schedule?.windows as Window[] | null) ?? []).map((w, i) => ({ w, i })).filter((x) => x.w.mode === 'time_limited');
  const mine = minutes[schedule?.id ?? ''] ?? {};
  const wrong = !!rules.ssid(wifi);
  const save = useMutation({
    mutationFn: async () => {
      for (const [sid, by] of Object.entries(minutes)) await change('schedule', '/schedules', sid, (was) => ({ windows: (was.windows as Window[]).map((w, i) => ({ ...w, limitMinutes: by[i] ?? w.limitMinutes })) }));
      if (!car || !wifi.trim()) return;
      await change('policy', '/policies', car, () => ({ triggers: { op: 'any', items: [{ kind: 'wifi_seen', name: wifi.trim() }] } }));
      for (const c of now.children) {
        await locked('child', c.id, async () => {
          const has = (await rest<{ policyIds: string[] | null }>('GET', `${API}/children/${c.id}/policies`)).policyIds ?? [];
          if (!has.includes(car)) await rest('PUT', `${API}/children/${c.id}/policies`, { policyIds: [car, ...has] });
        });
      }
    },
    onSuccess: () => qc.invalidateQueries(),
    onError: failed,
  });
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('setup.time.intro')}</Text>
      {ages.length > 1 && <SegmentedControl fullWidth value={shown} onChange={setShown} data={ages.map((a) => ({ value: a.age, label: a.name }))} />}
      {id && schedule === undefined && <Loader size="sm" />}
      {windows.map(({ w, i }) => (
        <Group key={`${shown}-${i}`} justify="space-between" wrap="nowrap">
          <div><Text size="sm" fw={600}>{days(w.daysMask)}</Text><Text size="sm" c="dimmed">{`${w.start} – ${w.end}`}</Text></div>
          <NumberInput w={130} aria-label={`${days(w.daysMask)}: ${t('f.limitMinutes')}`} suffix={` ${t('setup.time.unit')}`} min={0} max={1440} step={15} allowDecimal={false} value={mine[i] ?? w.limitMinutes}
            onChange={(v) => setMinutes((m) => ({ ...m, [schedule!.id]: { ...mine, [i]: Math.min(1440, Math.max(0, Number(v) || 0)) } }))} />
        </Group>
      ))}
      {car && now.children.length > 0 && (
        <KtFieldset legend={t('setup.time.car')}>
          <Text size="sm" c="dimmed">{t('setup.time.carText')}</Text>
          <KtTextInput rule={rules.ssid} {...info('triggerWifi', t('setup.time.carName'))} placeholder={t('setup.time.carNone')} value={wifi} maxLength={32} onChange={(e) => setWifi(e.currentTarget.value)} />
        </KtFieldset>
      )}
      <Feet back={back}>
        <Button variant="default" disabled={wrong || save.isPending} onClick={() => save.mutate(undefined, { onSuccess: another })}>{t('setup.time.another')}</Button>
        <Button disabled={wrong} loading={save.isPending} onClick={() => save.mutate(undefined, { onSuccess: next })}>{t('setup.next')}</Button>
      </Feet>
    </Stack>
  );
}

/** Without the apps on the server no device can be added. One button gets them from the newest release. */
function AppsStep({ now, back, next }: { now: SetupNow; back?: () => void; next: () => void }) {
  const { t } = useTranslation();
  const nav = useNavigate();
  const qc = useQueryClient();
  const updates = useQuery({
    queryKey: ['updates'], retry: false, queryFn: () => unwrap(api.GET('/api/v1/updates')),
    refetchInterval: (s) => (s.state.data?.agents.running ? 2000 : false),
  });
  const get = useMutation({
    mutationFn: async () => {
      const u = await unwrap(api.POST('/api/v1/updates/check'));
      if (u.checkError) throw new ApiError(502, 'no_apps', u.checkError);
      return u.agents.available ? unwrap(api.POST('/api/v1/updates/agents')) : u;
    },
    onSuccess: (u) => { qc.setQueryData(['updates'], u); void qc.invalidateQueries({ queryKey: ['agents'] }); },
  });
  const running = get.isPending || !!updates.data?.agents.running;
  useEffect(() => { if (!running) void qc.invalidateQueries({ queryKey: ['agents'] }); }, [running, qc]);
  const here = now.apps.length > 0;
  const problem = get.error ? errorText(get.error) : updates.data?.agents.error || (get.data && !running && !here && !updates.data?.agents.available ? t('setup.apps.none') : '');
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('setup.apps.intro')}</Text>
      {here && <Alert color="green" icon={<IconCheck size={16} />} title={t('setup.apps.here')}>{now.apps.map((a) => `${t(`os.${a.os}`)} ${a.version}`).join(', ')}</Alert>}
      {running && <Alert color="blue" icon={<Loader size="xs" />} title={t('up.agentsRunning')}>{t('setup.apps.wait')}</Alert>}
      {!here && !running && !updates.isError && <Group><Button loading={get.isPending} onClick={() => get.mutate()}>{t('setup.apps.get')}</Button></Group>}
      {!running && !here && (problem || updates.isError) && <Alert color="yellow" title={t('setup.apps.failed')}>{updates.isError ? errorText(updates.error) : problem}</Alert>}
      {!here && !running && (
        <Text size="sm">{t('setup.apps.byHand')} <Button size="compact-sm" variant="subtle" onClick={() => void nav({ to: '/$page/$tab', params: { page: 'settings', tab: 'agents' } })}>{t('setup.apps.openAgents')}</Button></Text>
      )}
      {!here && <Text size="sm" fw={600}>{t('setup.apps.needed')}</Text>}
      <Feet back={back}><Button variant={here ? 'filled' : 'default'} onClick={next}>{t(here ? 'setup.next' : 'setup.later')}</Button></Feet>
    </Stack>
  );
}

function DeviceStep({ now, back, next, toApps }: { now: SetupNow; back?: () => void; next: () => void; toApps: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  // A new device shows up by itself.
  useQuery({ queryKey: ['setup-devices'], refetchInterval: 5_000, queryFn: async () => { await qc.invalidateQueries({ queryKey: ['/devices'] }); return null; } });
  const has = now.devices.length > 0;
  return (
    <Stack>
      {now.devices.map((d) => <NewDevice key={d.id} device={d} now={now} />)}
      {!now.apps.length
        ? <Alert color="yellow" title={t('setup.apps.needed')}><Button size="compact-md" variant="light" onClick={toApps}>{t('setup.apps.title')}</Button></Alert>
        : <><Text size="sm" c="dimmed">{t(has ? 'setup.device.more' : 'setup.device.intro')}</Text><DeviceWays os={now.apps.some((a) => a.os === 'android') ? 'android' : 'windows'} opened /></>}
      <Feet back={back}><Button variant={has ? 'filled' : 'default'} onClick={next}>{t(has ? 'setup.next' : 'setup.later')}</Button></Feet>
    </Stack>
  );
}

/** A device that has just connected: who uses it, and the games of their policy. */
function NewDevice({ device, now }: { device: Ent; now: SetupNow }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const { id } = device;
  const [picked, setPicked] = useState<string | null>(null);
  const [games, setGames] = useState(true);
  const child = picked ?? (now.children.length === 1 ? now.children[0].id : null);
  const uses = useQuery({ queryKey: ['setup-assignment', id], queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/assignment', { params: { path: { id } } })) }).data;
  /** Groups with apps that the child's policies open on schedule. */
  const groups = useQuery({
    queryKey: ['setup-games', child], enabled: !!child && device.os === 'android',
    queryFn: async () => {
      const ids = (await rest<{ policyIds: string[] | null }>('GET', `${API}/children/${child}/policies`)).policyIds ?? [];
      const all = await Promise.all(ids.map((p) => rest<Ent>('GET', `${API}/policies/${p}`)));
      return all.flatMap((p) => (p.items as { softwareGroupId?: string; action?: string }[] | null) ?? []).flatMap((x) => (x.softwareGroupId && x.action === 'schedule' ? [x.softwareGroupId] : []));
    },
  }).data ?? [];
  const save = useMutation({
    mutationFn: () => locked('device', id, async () => {
      await unwrap(api.PUT('/api/v1/devices/{id}/assignment', { params: { path: { id } }, body: { loginMode: 'default_child', defaultChildId: child!, childIds: [child!] } }));
      if (games && groups.length) await rest('PUT', `${API}/devices/${id}/software-groups`, { softwareGroupIds: groups });
    }),
    onSuccess: () => qc.invalidateQueries(),
    onError: failed,
  });
  const names = (uses?.childIds ?? []).map((c) => now.children.find((x) => x.id === c)?.name).filter(Boolean).join(', ');
  return (
    <Alert color="green" icon={<IconCheck size={16} />} title={t('setup.device.connected', { name: device.name })}>
      {names ? <Text size="sm">{t('setup.device.usedBy', { names })}</Text> : now.children.length > 0 && uses && (
        <Stack gap="xs" align="flex-start">
          <Select label={t('f.whoUses')} data={now.children.map((c) => ({ value: c.id, label: c.name }))} value={child} onChange={setPicked} allowDeselect={false} />
          {groups.length > 0 && <Checkbox label={t('setup.device.games')} description={t('setup.device.gamesHint')} checked={games} onChange={(e) => setGames(e.currentTarget.checked)} />}
          <Button size="compact-md" disabled={!child} loading={save.isPending} onClick={() => save.mutate()}>{t('common.save')}</Button>
        </Stack>
      )}
    </Alert>
  );
}

function DoneStep({ now, back, finish, finishing }: { now: SetupNow; back?: () => void; finish: () => void; finishing: boolean }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const examples = !!(now.setup!.examples?.childId || now.setup!.examples?.deviceId);
  // Once there is a child and a device of their own, the made-up ones are only in the way.
  const [away, setAway] = useState(now.children.length > 0 && now.devices.length > 0);
  const end = useMutation({
    mutationFn: async () => { if (examples && away) await unwrap(api.DELETE('/api/v1/setup/examples')); },
    onSuccess: () => { finish(); void qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'setup' }); },
    onError: failed,
  });
  return (
    <Stack>
      {!now.apps.length && <Alert color="yellow">{t('setup.apps.needed')}</Alert>}
      <List size="sm" spacing="xs">{(['notify', 'check', 'policies', 'backup'] as const).map((k) => <List.Item key={k}>{t(`setup.done.${k}`)}</List.Item>)}</List>
      {examples && <Checkbox label={t('setup.done.remove')} description={t('setup.removeBody')} checked={away} onChange={(e) => setAway(e.currentTarget.checked)} />}
      <Feet back={back}><Button loading={end.isPending || finishing} onClick={() => end.mutate()}>{t('setup.done.finish')}</Button></Feet>
    </Stack>
  );
}
