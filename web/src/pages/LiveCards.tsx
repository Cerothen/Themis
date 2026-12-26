import { Badge, Button, Card, Group, Modal, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconDeviceDesktop, IconMessage, IconPigMoney, IconVolume } from '@tabler/icons-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { KtBar } from '../kit/KtBar';
import { KtColorDot } from '../kit/KtColorBadge';
import { KtDeviceState, stateColors, type DeviceState } from '../kit/KtDeviceState';
import { useEditor } from '../kit/KtEditorStack';
import { useFormat } from '../lib/format';
import { openScreen } from './DeviceWindow';
import { MessageChildren, usedBy, VolumeOfChildren } from './SendMessage';

const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
/** Quick gift on a child's card, in seconds. */
const GIFT = 15 * 60;
/** Bars without a limit of their own are at least this long, so that a few minutes look like a few. */
const LEAST = 2 * 3600;
/** Time left turns orange and red below these. */
const SOON = 15 * 60, NOW = 5 * 60;

/** Events refresh this at once; the interval is for time running down. */
const useLiveNow = () => useQuery({ queryKey: ['live'], queryFn: () => unwrap(api.GET('/api/v1/live')), refetchInterval: 60_000 }).data;

/** What stands under the count of children: how many are on a device. */
export function ChildrenNow() {
  const { t } = useTranslation();
  const live = useLiveNow();
  const children = live?.children ?? [];
  const all = children.length;
  if (!all) return null;
  const n = children.filter((c) => usedBy(c.id, live?.devices ?? []).length).length;
  const label = t('live.using', { n, all });
  return <><KtBar label={label} full={all} parts={[{ value: n, color: 'green' }]} /><Text size="xs" c="dimmed" mt={4}>{label}</Text></>;
}

/** What stands under the count of devices: how many are in which state. */
export function DevicesNow() {
  const { t } = useTranslation();
  const devices = useLiveNow()?.devices ?? [];
  if (!devices.length) return null;
  const states = (Object.keys(stateColors) as DeviceState[]).map((s) => ({ s, value: devices.filter((d) => d.state === s).length, color: stateColors[s] })).filter((x) => x.value);
  const label = states.map((x) => `${x.value} ${t(`devState.${x.s}`)}`).join(' · ');
  return <><KtBar label={label} full={devices.length} parts={states} /><Text size="xs" c="dimmed" mt={4}>{label}</Text></>;
}

function Line({ label, children }: { label: string; children: ReactNode }) {
  return <Group justify="space-between" gap="xs" wrap="nowrap"><Text size="sm" c="dimmed">{label}</Text><Text size="sm" ta="right">{children}</Text></Group>;
}

/** The time left on a device as a part of all the time there was, with banked time in its own colour. */
function LeftBar({ now }: { now: NonNullable<Schemas['DeviceLive']['now']> }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const { remainingSeconds: left, usedSeconds: used, bankedSeconds: banked = 0 } = now;
  if (left === undefined || used === undefined) return null; // no limit, or an app from before it told
  return <KtBar label={t('live.leftOf', { time: fmt.duration(left), all: fmt.duration(left + used) })} full={left + used}
    parts={[{ value: left - Math.min(banked, left), color: left <= NOW ? 'red' : left <= SOON ? 'orange' : 'green' }, { value: Math.min(banked, left), color: 'yellow' }]} />;
}

/** One device's screen at once, or a choice of them. */
function ScreenButton({ name, devices }: { name: string; devices: Schemas['DeviceLive'][] }) {
  const { t } = useTranslation();
  const [picking, setPicking] = useState(false);
  return (
    <>
      <Button size="compact-xs" variant="subtle" leftSection={<IconDeviceDesktop size={14} />} disabled={!devices.length} title={devices.length ? undefined : t('live.idle')}
        onClick={() => (devices.length === 1 ? openScreen(devices[0].id) : setPicking(true))}>{t('live.screen')}</Button>
      <Modal opened={picking && devices.length > 0} onClose={() => setPicking(false)} title={t('live.screen')}>
        <Stack gap="xs">
          <Text size="sm">{t('live.pickScreen', { name })}</Text>
          {devices.map((d) => (
            <Button key={d.id} variant="light" justify="flex-start" leftSection={<IconDeviceDesktop size={16} />} onClick={() => { setPicking(false); openScreen(d.id); }}>
              {[d.name, d.now?.appLabel || d.now?.package].filter(Boolean).join(' · ')}
            </Button>
          ))}
        </Stack>
      </Modal>
    </>
  );
}

/** [most] is the longest use today and the fullest bank among the children, so that their bars compare. */
function ChildCard({ child, devices, most }: { child: Schemas['ChildLive']; devices: Schemas['DeviceLive'][]; most: { today: number; bank: number } }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const ed = useEditor();
  const qc = useQueryClient();
  const [Doing, setDoing] = useState<typeof MessageChildren | null>(null);
  const active = usedBy(child.id, devices);
  const reachable = active.some((d) => can('devices.command', d.id));
  const adjustable = active.some((d) => d.os !== 'ios' && can('devices.command', d.id));
  const usual = child.usualSeconds;
  const bank = Math.max(child.bankSeconds - Math.max(0, ...devices.map((d) => d.now?.bankedSeconds ?? 0)), 0);
  const give = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/children/{id}/time', { params: { path: { id: child.id } }, body: { target: 'now', seconds: GIFT } })),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['live'] }); notifications.show({ message: t('common.saved'), color: 'green' }); },
    onError: failed,
  });
  return (
    <Card withBorder>
      <Stack gap={6} h="100%">
        <Group justify="space-between" wrap="nowrap">
          <Group gap={6} wrap="nowrap"><KtColorDot color={child.color} /><Text fw={600}>{child.name}</Text></Group>
          {can('children.time', child.id) && <Button size="compact-xs" variant="light" loading={give.isPending} onClick={() => give.mutate()}>{t('live.give', { time: fmt.duration(GIFT) })}</Button>}
        </Group>
        {devices.length === 0 && <Text size="sm" c="dimmed">{t('live.idle')}</Text>}
        {devices.map((d) => (
          <Stack key={d.id} gap={4}><Line label={d.name}>
            {[d.now?.appLabel || d.now?.package, d.now?.remainingSeconds !== undefined && t('live.left', { time: fmt.duration(d.now.remainingSeconds) })].filter(Boolean).join(' · ') || t('devState.awake')}
            {!!d.now?.bankedSeconds && <> <IconPigMoney size={16} style={{ verticalAlign: '-3px' }} aria-hidden /> {t('live.banked', { time: fmt.duration(d.now.bankedSeconds) })}</>}
          </Line>{d.now && <LeftBar now={d.now} />}</Stack>
        ))}
        <Line label={t('live.today')}>{fmt.duration(child.todaySeconds)}{usual > 0 && <Text span size="sm" c="dimmed"> · {t('live.usual', { time: fmt.duration(usual) })}</Text>}</Line>
        <KtBar label={`${t('live.today')}: ${fmt.duration(child.todaySeconds)}`} full={usual ? Math.max(usual, child.todaySeconds) : most.today}
          parts={usual ? [{ value: Math.min(child.todaySeconds, usual), color: 'blue' }, { value: child.todaySeconds - usual, color: 'orange' }] : [{ value: child.todaySeconds, color: 'blue' }]} />
        <Line label={t('live.bank')}>{fmt.duration(bank)}</Line>
        <KtBar label={`${t('live.bank')}: ${fmt.duration(bank)}`} full={most.bank} parts={[{ value: bank, color: 'yellow' }]} />
        {child.tempUntil && <Badge color="yellow" variant="light">{t('live.temp', { mode: t(`kid.mode.${child.tempMode ?? 'unlimited'}`), when: fmt.time(child.tempUntil) })}</Badge>}
        <Group gap={4} mt="auto">
          <Button size="compact-xs" variant="subtle" onClick={() => ed.open('child', child.id)}>{t('common.open')}</Button>
          {can('devices.command') && <Button size="compact-xs" variant="subtle" leftSection={<IconMessage size={14} />} disabled={!reachable} title={reachable ? undefined : t('live.idle')} onClick={() => setDoing(() => MessageChildren)}>{t('live.message')}</Button>}
          {can('devices.command') && <Button size="compact-xs" variant="subtle" leftSection={<IconVolume size={14} />} disabled={!adjustable} title={adjustable ? undefined : t('live.idle')} onClick={() => setDoing(() => VolumeOfChildren)}>{t('vol.short')}</Button>}
          {can('devices.screen') && <ScreenButton name={child.name} devices={active.filter((d) => d.os !== 'ios' && can('devices.screen', d.id))} />}
        </Group>
        {Doing && <Doing rows={[child]} onClose={() => setDoing(null)} />}
      </Stack>
    </Card>
  );
}

/** Right now: each child's screen time, and whether each device can be reached. */
export function LiveCards() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const ed = useEditor();
  const live = useLiveNow();
  const children = live?.children ?? [];
  const devices = live?.devices ?? [];
  const most = { today: Math.max(LEAST, ...children.map((c) => c.todaySeconds)), bank: Math.max(LEAST, ...children.map((c) => c.bankSeconds)) };
  return (
    <>
      {children.length > 0 && (
        <Stack gap="xs">
          <Title order={5}>{t('live.title')}</Title>
          <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
            {children.map((c) => <ChildCard key={c.id} child={c} most={most} devices={devices.filter((d) => d.connection === 'online' && d.now?.childId === c.id)} />)}
          </SimpleGrid>
        </Stack>
      )}
      {devices.length > 0 && (
        <Card withBorder>
          <Title order={5} mb="xs">{t('nav.devices')}</Title>
          <Stack gap={6}>
            {devices.map((d) => (
              <Group key={d.id} justify="space-between" gap="xs" style={{ cursor: 'pointer' }} onClick={() => ed.open('device', d.id)}>
                <Text size="sm">{d.name}</Text>
                <Group gap="xs" wrap="nowrap" ml="auto">
                  {d.battery !== undefined && (
                    <Group gap={6} wrap="nowrap">
                      <div style={{ width: 48 }}><KtBar label={t('live.battery', { n: fmt.number(d.battery) })} full={100} parts={[{ value: d.battery, color: d.battery < 20 ? 'orange' : 'green' }]} /></div>
                      <Text size="sm" ta="right" miw={36} c={d.battery < 20 ? 'orange' : 'dimmed'}>{fmt.number(d.battery)}%</Text>
                    </Group>
                  )}
                  <Text size="sm" c="dimmed" style={{ whiteSpace: 'nowrap' }}>{d.lastSeenAt ? fmt.relative(d.lastSeenAt) : t('f.never')}</Text>
                  <KtDeviceState state={d.state} />
                </Group>
              </Group>
            ))}
          </Stack>
        </Card>
      )}
    </>
  );
}

/** Requests waiting for a parent, answered with one press. */
export function WaitingCard() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const nav = useNavigate();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['requests', false], queryFn: () => unwrap(api.GET('/api/v1/requests')) });
  const decide = useMutation({
    mutationFn: (v: { kind: 'time' | 'chores'; id: string; approve: boolean; minutes?: number }) =>
      v.kind === 'time'
        ? unwrap(api.POST('/api/v1/requests/time/{id}', { params: { path: { id: v.id } }, body: { approve: v.approve, minutes: v.minutes } }))
        : unwrap(api.POST('/api/v1/requests/chores/{id}', { params: { path: { id: v.id } }, body: { approve: v.approve } })),
    onError: failed,
    onSettled: () => { void qc.invalidateQueries({ queryKey: ['requests'] }); void qc.invalidateQueries({ queryKey: ['live'] }); },
  });
  const time = can('requests.decide') ? (q.data?.time ?? []) : [];
  const apps = can('requests.decide') ? (q.data?.apps ?? []) : [];
  const chores = can('chores.manage') ? (q.data?.chores ?? []) : [];
  const all = () => void nav({ to: '/$page/$tab', params: { page: 'children', tab: 'requests' } });
  if (time.length + apps.length + chores.length === 0) return null;
  const row = (id: string, text: string, buttons: ReactNode) => (
    <Group key={id} justify="space-between" wrap="nowrap"><Text size="sm">{text}</Text><Group gap="xs" wrap="nowrap">{buttons}</Group></Group>
  );
  const answer = (v: { kind: 'time' | 'chores'; id: string; minutes?: number }) => (
    <>
      <Button size="compact-sm" disabled={decide.isPending} onClick={() => decide.mutate({ ...v, approve: true })}>{t('req.approve')}</Button>
      <Button size="compact-sm" variant="default" disabled={decide.isPending} onClick={() => decide.mutate({ ...v, approve: false })}>{t('req.deny')}</Button>
    </>
  );
  return (
    <Card withBorder>
      <Title order={5} mb="xs">{t('live.waiting')}</Title>
      <Stack gap="xs">
        {time.map((r) => row(r.id, [r.childName, fmt.duration(r.minutes * 60), r.reason].filter(Boolean).join(' · '), answer({ kind: 'time', id: r.id, minutes: r.minutes })))}
        {chores.map((r) => row(r.id, `${r.childName} · ${r.chore} · ${fmt.duration(r.rewardSeconds)}`, answer({ kind: 'chores', id: r.id })))}
        {apps.map((r) => row(r.id, `${r.childName} · ${r.label || r.package}`, <Button size="compact-sm" variant="light" onClick={all}>{t('common.open')}</Button>))}
      </Stack>
    </Card>
  );
}
