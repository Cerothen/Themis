import { Badge, Button, Card, Group, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconPigMoney } from '@tabler/icons-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { KtColorDot } from '../kit/KtColorBadge';
import { KtDeviceState } from '../kit/KtDeviceState';
import { useEditor } from '../kit/KtEditorStack';
import { useFormat } from '../lib/format';

const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
/** Quick gift on a child's card, in seconds. */
const GIFT = 15 * 60;

function Line({ label, children }: { label: string; children: ReactNode }) {
  return <Group justify="space-between" gap="xs" wrap="nowrap"><Text size="sm" c="dimmed">{label}</Text><Text size="sm" ta="right">{children}</Text></Group>;
}

function ChildCard({ child, devices }: { child: Schemas['ChildLive']; devices: Schemas['DeviceLive'][] }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const ed = useEditor();
  const qc = useQueryClient();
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
          <Line key={d.id} label={d.name}>
            {[d.now?.appLabel || d.now?.package, d.now?.remainingSeconds !== undefined && t('live.left', { time: fmt.duration(d.now.remainingSeconds) })].filter(Boolean).join(' · ') || t('devState.awake')}
            {!!d.now?.bankedSeconds && <> <IconPigMoney size={16} style={{ verticalAlign: '-3px' }} aria-hidden /> {t('live.banked', { time: fmt.duration(d.now.bankedSeconds) })}</>}
          </Line>
        ))}
        <Line label={t('live.today')}>{fmt.duration(child.todaySeconds)}</Line>
        <Line label={t('live.bank')}>{fmt.duration(Math.max(child.bankSeconds - Math.max(0, ...devices.map((d) => d.now?.bankedSeconds ?? 0)), 0))}</Line>
        {child.tempUntil && <Badge color="yellow" variant="light">{t('live.temp', { mode: t(`kid.mode.${child.tempMode ?? 'unlimited'}`), when: fmt.time(child.tempUntil) })}</Badge>}
        <div style={{ marginTop: 'auto' }}><Button size="compact-xs" variant="subtle" onClick={() => ed.open('child', child.id)}>{t('common.open')}</Button></div>
      </Stack>
    </Card>
  );
}

/** Right now: each child's screen time, and whether each device can be reached. */
export function LiveCards() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const ed = useEditor();
  // Events refresh this at once; the interval is for time running down.
  const q = useQuery({ queryKey: ['live'], queryFn: () => unwrap(api.GET('/api/v1/live')), refetchInterval: 60_000 });
  const children = q.data?.children ?? [];
  const devices = q.data?.devices ?? [];
  return (
    <>
      {children.length > 0 && (
        <Stack gap="xs">
          <Title order={5}>{t('live.title')}</Title>
          <SimpleGrid cols={{ base: 1, sm: 2, lg: 3 }}>
            {children.map((c) => <ChildCard key={c.id} child={c} devices={devices.filter((d) => d.connection === 'online' && d.now?.childId === c.id)} />)}
          </SimpleGrid>
        </Stack>
      )}
      {devices.length > 0 && (
        <Card withBorder>
          <Title order={5} mb="xs">{t('nav.devices')}</Title>
          <Stack gap={6}>
            {devices.map((d) => (
              <Group key={d.id} justify="space-between" wrap="nowrap" style={{ cursor: 'pointer' }} onClick={() => ed.open('device', d.id)}>
                <Text size="sm">{d.name}</Text>
                <Group gap="xs" wrap="nowrap">
                  {d.battery !== undefined && <Text size="sm" c={d.battery < 20 ? 'orange' : 'dimmed'}>{fmt.number(d.battery)}%</Text>}
                  <Text size="sm" c="dimmed">{d.lastSeenAt ? fmt.relative(d.lastSeenAt) : t('f.never')}</Text>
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
