import { Alert, Badge, Button, Group, Image, Loader, Modal, PasswordInput, Select, SimpleGrid, Stack, Switch, Table, Text, Textarea, TextInput, UnstyledButton } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconBell, IconBellOff, IconBolt, IconDeviceDesktop, IconDownload, IconExternalLink, IconLock, IconLockOpen, IconMapPin, IconPlayerPause, IconPlayerPlay, IconRefresh } from '@tabler/icons-react';
import { queryOptions, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { lazy, Suspense, useEffect, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan, useCapabilities, useMe } from '../api/hooks';
import { HelpTitle, info } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { useAppId } from '../lib/appId';
import i18n from '../i18n';
import { KtTextarea } from '../kit/KtInput';
import { rules } from '../lib/validate';
import { useConfirm } from '../kit/KtConfirm';
import { useRegistryText } from '../lib/registryText';
import { KtAgentVersion } from '../kit/KtAgentVersion';
import { KtFieldset } from '../kit/KtFieldset';
import { useGamePackages } from './GamePlay';
import type { KtRowAction } from '../kit/KtDataTable';
import type { Ent } from '../entities/rest';
import { KtDeviceState } from '../kit/KtDeviceState';
import { KtTierBadge } from '../kit/KtTierBadge';
import { minAndroid } from '../kit/support';
import { useFormat } from '../lib/format';
import { RemoveExamples } from './RemoveExamples';
import { limitOf, VolumeForm } from './Volume';

const UsbSetup = lazy(() => import('./UsbSetup').then((m) => ({ default: m.UsbSetup })));

export const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
export const sendCommand = (id: string, kind: string, payload?: unknown) => unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id } }, body: { kind, payload } }));
/** The live screen, always in a tab of its own: one for each device, which comes to the front when it is open already. It starts with only watching. */
export function openScreen(id: string) {
  const tab = window.open(`/screen/${id}`, `screen-${id}`);
  if (tab) tab.focus();
  else notifications.show({ message: i18n.t('dev.popOutBlocked'), color: 'yellow' });
}
export const ended = (s?: string) => s === 'done' || s === 'failed' || s === 'cancelled';

/** Sends commands and says whether each one went out now or waits for the device. */
export function useSend(id = '') {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: (v: { id?: string; kind: string; payload?: unknown }) => sendCommand(v.id ?? id, v.kind, v.payload),
    onSuccess: (c) => notifications.show({ message: t(c.status === 'queued' ? 'dev.queued' : 'dev.sent'), color: 'green' }),
    onError: failed,
  });
}

/** Follows one command until the device has answered it. */
export function useAnswer(id: string, command: string | null) {
  return useQuery({
    queryKey: ['device-command', id, command],
    enabled: !!command,
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands/{command}', { params: { path: { id, command: command! } } })),
    refetchInterval: (q) => (ended(q.state.data?.status) ? false : 1500),
  });
}

/** A device stops ringing by itself after this long. */
const RING_MS = 5 * 60_000;
/** The server sends a wake-up twice, with 75 seconds after each, before it counts as missed. */
const WAKE_MS = 3 * 60_000;

/** Wakes a device and says what came of it. */
function useWake() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  /** Follows a wake-up until the device got in touch or the server gave up on it. */
  const answers = async (id: string) => {
    const began = Date.now();
    const note = notifications.show({ message: t('dev.wakeResult.sent'), loading: true, autoClose: false });
    const end = (message: string, color: string) => notifications.update({ id: note, message, color, loading: false, autoClose: 8000 });
    while (Date.now() - began < WAKE_MS) {
      await new Promise((r) => { setTimeout(r, 2000); });
      const s = await qc.fetchQuery({ ...deviceStatus(id), staleTime: 0 }).catch(() => null);
      if (!s) continue;
      if (s.wakeups?.answered || (s.lastSeenAt && s.wakeups?.sentAt && s.lastSeenAt >= s.wakeups.sentAt)) return end(t('dev.wakeResult.answered', { time: `${Math.max(1, Math.round((Date.now() - began) / 1000))} s` }), 'green');
      if (s.wakeups?.answered === false) break;
    }
    end(t('dev.wakeResult.missed'), 'red');
  };
  return useMutation({
    mutationFn: (id: string) => unwrap(api.POST('/api/v1/devices/{id}/wake', { params: { path: { id } } })),
    onSuccess: (r, id) => {
      if (r.result === 'sent') return void answers(id);
      if (r.result === 'failed') void qc.invalidateQueries({ queryKey: deviceStatus(id).queryKey });
      notifications.show({ message: r.result === 'failed' ? `${t('dev.wakeResult.failed')} ${unconnected(r.error) ? t('dev.wakeUnconnected', { app: t('dev.pushApp') }) : r.error ?? ''}` : t(`dev.wakeResult.${r.result}`), autoClose: r.result === 'failed' ? 20_000 : undefined, color: r.result === 'failed' ? 'red' : r.result === 'no_target' ? 'yellow' : 'green' });
    },
    onError: failed,
  });
}

/** The buttons a parent wants at hand whatever tab is open: wake, sync, and ring or stop ringing. */
export function DeviceFooter({ id }: { id: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const qc = useQueryClient();
  const command = can('devices.command', id);
  const send = useSend(id);
  const recent = useQuery({ queryKey: ['device-commands', id], enabled: command, queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands', { params: { path: { id } } })), refetchInterval: 15_000 });
  const wake = useWake();
  const example = useDeviceStatus(id).data?.example;
  if (!command || example) return null;
  // Ringing is known from the last ring or stop, also one sent from another browser.
  const last = (recent.data ?? []).filter((c) => c.kind === 'ring' || c.kind === 'stop_ring').sort((a, b) => b.createdAt.localeCompare(a.createdAt))[0];
  const since = last?.ackedAt ?? last?.createdAt;
  const ringing = last?.kind === 'ring' && last.status !== 'failed' && last.status !== 'cancelled' && (!last.ackedAt || Date.now() - Date.parse(since!) < RING_MS);
  const ring = () => send.mutate({ kind: ringing ? 'stop_ring' : 'ring' }, { onSuccess: () => void qc.invalidateQueries({ queryKey: ['device-commands', id] }) });
  return (
    <Group gap="xs">
      <Button variant="light" size="compact-md" loading={wake.isPending} onClick={() => wake.mutate(id)}>{t('dev.wakeNow')}</Button>
      <Button variant="light" size="compact-md" onClick={() => send.mutate({ kind: 'sync' })}>{t('dev.syncNow')}</Button>
      <Button variant={ringing ? 'filled' : 'light'} color={ringing ? 'red' : undefined} size="compact-md" onClick={ring}>{t(ringing ? 'dev.cmd.stop_ring' : 'dev.cmd.ring')}</Button>
    </Group>
  );
}

/** Minutes the rules pause for from the list; the device's window offers more. */
const PAUSE = 15;

/** The systems that can do a command; one that isn't here works on all. */
const ONLY: Record<string, string[]> = { lock: ['android', 'windows'], unlock_screen: ['android'], locate: ['android'], update_app: ['android', 'windows'] };
const works = (kind: string, os: unknown) => !ONLY[kind] || ONLY[kind].includes(String(os));

/** What the list of devices offers for each one without opening its window. */
export function useDeviceActions(): KtRowAction<Ent>[] {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const wake = useWake();
  const send = useSend();
  const command = (group: string, label: string, Icon: typeof IconLock, kind: string, payload?: unknown): KtRowAction<Ent> => ({
    group, label, icon: <Icon size={16} />, hidden: (r) => !can('devices.command', r.id) || !works(kind, r.os), onClick: (r) => send.mutate({ id: r.id, kind, payload }),
  });
  const all: KtRowAction<Ent>[] = [
    { group: 'screen', label: t('dev.openScreen'), icon: <IconDeviceDesktop size={16} />, hidden: (r) => r.os === 'ios' || !can('devices.screen', r.id), onClick: (r) => openScreen(r.id) },
    { group: 'contact', label: t('dev.wakeNow'), icon: <IconBolt size={16} />, hidden: (r) => !can('devices.command', r.id), onClick: (r) => wake.mutate(r.id) },
    command('contact', t('dev.syncNow'), IconRefresh, 'sync'),
    command('find', t('dev.cmd.ring'), IconBell, 'ring'),
    command('find', t('dev.cmd.stop_ring'), IconBellOff, 'stop_ring'),
    command('find', t('dev.cmd.locate'), IconMapPin, 'locate'),
    command('lock', t('dev.cmd.lock'), IconLock, 'lock'),
    command('lock', t('dev.cmd.unlock_screen'), IconLockOpen, 'unlock_screen'),
    command('rules', `${t('dev.pause')} (${fmt.duration(PAUSE * 60)})`, IconPlayerPause, 'pause_restrictions', { minutes: PAUSE }),
    command('rules', t('dev.resume'), IconPlayerPlay, 'resume_restrictions'),
    command('app', t('dev.cmd.update_app'), IconDownload, 'update_app'),
  ];
  // The example device takes no commands.
  return all.map((a) => ({ ...a, hidden: (r) => r.state === 'example' || !!a.hidden?.(r) }));
}

/** Nothing is asked of a device until the parent says so. */
export function ConnectFirst({ hint, children }: { hint: string; children: () => ReactNode }) {
  const { t } = useTranslation();
  const [on, setOn] = useState(false);
  if (on) {
    return (
      <Stack gap="xs">
        <Group justify="flex-end"><Button size="compact-sm" variant="subtle" color="red" onClick={() => setOn(false)}>{t('dev.disconnect')}</Button></Group>
        {children()}
      </Stack>
    );
  }
  return (
    <Stack align="center" py="xl">
      <Text size="sm" c="dimmed" ta="center">{hint}</Text>
      <Button onClick={() => setOn(true)}>{t('dev.connect')}</Button>
    </Stack>
  );
}

/** What the device last reported; nothing while it is still being added. */
const deviceStatus = (id: string) => queryOptions({
  queryKey: ['device-status', id],
  queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/status', { params: { path: { id } } })),
});
export const useDeviceStatus = (id?: string | null) => useQuery({ ...deviceStatus(id ?? ''), enabled: !!id, refetchInterval: 30_000 });

/** Says that wake-ups fail, and what is known about why. */
/** ntfy answers 507 when no push app has listened for a device in a day. */
const unconnected = (error?: string) => !!error?.includes('507');

function WakeTrouble({ w }: { w?: Schemas['DevicesWakeups'] }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  if (!w || (!w.missed && !w.limited && !unconnected(w.error))) return null;
  const app = w.app || t('dev.pushApp');
  return (
    <Alert color={w.missed || unconnected(w.error) ? 'orange' : 'yellow'} title={w.missed ? t('dev.wakeMissed', { count: w.missed }) : undefined}>
      {w.missed > 0 && <Text size="sm">{t('dev.wakeMissedText', { when: fmt.relative(w.sentAt) })}</Text>}
      {w.error && <Text size="sm">{unconnected(w.error) ? t('dev.wakeUnconnected', { app }) : t('dev.wakeError', { error: w.error })}</Text>}
      {w.limited && <Text size="sm">{t('dev.wakeLimited', { app })}</Text>}
    </Alert>
  );
}

type Status = Schemas['DeviceStatus'];

/** An Android device that no push can wake yet. */
const needsPush = (s: Status) => s.os === 'android' && !s.wake && !s.releasedAt;

const NTFY = 'io.heckel.ntfy';

/** Installs ntfy from the store, the push app this app registers with by itself at its next check-in. */
function GetNtfy({ id }: { id: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const [sent, setSent] = useState<string | null>(null);
  const apps = useQuery({ queryKey: ['device-apps', id], queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/apps', { params: { path: { id } } })) });
  const go = useMutation({ mutationFn: () => sendCommand(id, 'install_app', { source: 'play', id: NTFY, name: 'ntfy' }), onSuccess: (c) => setSent(c.id), onError: failed });
  const answer = useAnswer(id, sent).data;
  if ((apps.data ?? []).some((a) => a.package === NTFY)) return <Text size="sm" component="span">{t('dev.ntfyThere')}</Text>;
  if (!can('devices.install', id)) return <Text size="sm" component="span" c="dimmed">{t('dev.ntfyWhy')}</Text>;
  const over = ended(answer?.status);
  const said = answer?.result as { message?: string; error?: string } | undefined;
  return (
    <Stack gap={4} align="flex-start">
      <Button size="compact-sm" variant="light" leftSection={<IconDownload size={14} />} loading={go.isPending || (!!sent && !over)} onClick={() => go.mutate()}>{t('dev.ntfyGet')}</Button>
      <Text size="xs" c={answer?.status === 'failed' ? 'red' : 'dimmed'}>{over ? said?.error ?? said?.message ?? '' : t(sent ? 'dev.ntfySent' : 'dev.ntfyWhy')}</Text>
    </Stack>
  );
}

/** What keeps the app from being updated, and a way to put it right. */
function AppTrouble({ s, app }: { s: Status; app?: Schemas['AppID'] }) {
  const { t } = useTranslation();
  const can = useCan();
  const [usb, setUsb] = useState(false);
  if (s.os !== 'android') return null;
  const p = s.updateProblem;
  const foreign = !!app && !!s.packageName && s.packageName !== app.packageName && !(app.former ?? []).some((f) => f.packageName === s.packageName);
  const others = s.otherAgents ?? [];
  const again = s.releasedAt || foreign || p?.reason === 'key';
  if (!again && !p && !others.length) return null;
  return (
    <>
      {s.releasedAt ? <Alert color="orange" title={t('dev.released')}>{t('dev.releasedText')}</Alert> : foreign && <Alert color="orange" title={t('dev.foreign')}>{t('dev.foreignText')}</Alert>}
      {p && (
        <Alert color="orange" title={t('dev.noUpdate', { version: p.version })}>
          <Text size="sm">{t(`dev.noUpdateWhy.${p.reason}`)}</Text>
          {p.adb && <Text size="sm">{t(`dev.noUpdateAdb.${p.adb}`)}</Text>}
          {p.message && <Text size="xs" c="dimmed">{t('dev.androidSaid', { text: p.message })}</Text>}
        </Alert>
      )}
      {others.map((o) => <Alert key={o.package} color={o.off ? 'blue' : 'red'} title={t(o.off ? 'dev.otherOff' : 'dev.otherOn')}>{t(o.off ? 'dev.otherOffText' : 'dev.otherOnText', { name: `${o.label ?? ''} (${o.package})`.trim() })}</Alert>)}
      {again && can('devices.enroll') && can('devices.remove', s.id) && <Group><Button variant="light" onClick={() => setUsb(true)}>{t('dev.setUpAgain')}</Button></Group>}
      <Modal opened={usb} onClose={() => setUsb(false)} title={<HelpTitle to={WINDOW_HELP.moveDevice}>{t('dev.setUpAgain')}</HelpTitle>} size="lg">
        {usb && <Suspense><UsbSetup device={{ id: s.id, name: s.name }} /></Suspense>}
      </Modal>
    </>
  );
}

/** In the place of a status that nothing will ever report. */
function ExampleDevice() {
  const { t } = useTranslation();
  const admin = useCan()('admin');
  return (
    <Alert color="grape" title={t('devState.example')}>
      <Stack align="flex-start">
        <Text size="sm">{t('setup.exampleDevice')}</Text>
        {admin && <RemoveExamples />}
      </Stack>
    </Alert>
  );
}

/** Everything the device reports about itself. */
export function DeviceStatusPanel({ id }: { id: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const word = useRegistryText();
  const caps = useCapabilities();
  const q = useDeviceStatus(id);
  const app = useAppId().data;
  const packages = useGamePackages();
  const s = q.data;
  if (!s) return <Loader size="sm" />;
  if (s.example) return <ExampleDevice />;
  const tooNew = s.webEngine ? (packages.data ?? []).filter((g) => (g.versions?.[0]?.manifest.minChrome ?? 0) > s.webEngine!).map((g) => g.versions![0].manifest.name) : [];
  const names = new Map((caps.data?.features ?? []).map((f) => [f.id, f.name]));
  const place = s.location;
  const rows: [string, string, ReactNode?][] = [
    [t('f.model'), `${s.manufacturer} ${s.model}`],
    [t('f.os'), s.os === 'android' && s.sdk ? minAndroid(s.sdk) : `${t(`os.${s.os}`)} ${s.osVersion}`],
    [t('f.agentVersion'), s.agentVersion, <KtAgentVersion key="v" os={s.os} version={s.agentVersion} />],
    [t('dev.appName'), s.packageName ?? ''],
    [t('dev.root'), s.root ? t('dev.rootOn') : ''],
    [t('dev.webEngine'), s.webEngine ? `Chrome ${s.webEngine}` : ''],
    [t('dev.battery'), s.battery === undefined ? '' : `${s.battery}%`],
    [t('dev.timezone'), s.timezone],
    [t('f.number'), s.phoneNumber ?? ''],
    [t('f.enrolled'), fmt.dateTime(s.enrolledAt)],
    [t('f.lastSeen'), fmt.relative(s.lastSeenAt)],
    [t('f.nextCheckin'), s.connection === 'asleep' && s.nextCheckinAt ? fmt.dateTime(s.nextCheckinAt) : ''],
    [t('dev.wake'), [t(`dev.wakeBy_${s.wake ?? 'none'}`), s.wakeups?.app].filter(Boolean).join(', ')],
    ...(needsPush(s) ? [[t('dev.wakeGet'), ' - ', <GetNtfy key="ntfy" id={id} />] as [string, string, ReactNode]] : []),
    [t('dev.wakeLast'), s.wakeups?.sentAt ? `${fmt.relative(s.wakeups.sentAt)}, ${t(`dev.wakeWas.${s.wakeups.answered === undefined ? 'open' : s.wakeups.answered ? 'answered' : 'missed'}`)}` : ''],
    [t('dev.rulesAt'), fmt.relative(s.lastRulesAt)],
    [t('dev.uploadAt'), fmt.relative(s.lastUploadAt)],
    [t('dev.app'), s.now?.appLabel || s.now?.package || ''],
    [t('dev.timeLeft'), s.now?.remainingSeconds === undefined ? '' : [fmt.duration(s.now.remainingSeconds), s.now.bankedSeconds && t('live.banked', { time: fmt.duration(s.now.bankedSeconds) })].filter(Boolean).join(' · ')],
  ];
  return (
    <Stack>
      <Group gap="xs">
        <KtDeviceState state={s.state} />
        <KtTierBadge tier={s.controlTier} label={word(caps.data?.tiers?.find((x) => x.id === s.controlTier)?.name ?? '')} />
      </Group>
      {s.silentSince && <Alert color="orange">{t('dev.silent', { when: fmt.relative(s.silentSince) })}</Alert>}
      <WakeTrouble w={s.wakeups} />
      <AppTrouble s={s} app={app} />
      {tooNew.length > 0 && <Alert color="yellow">{t('dev.gamesTooNew', { games: tooNew.join(', ') })}</Alert>}
      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="xs">
        {rows.filter(([, v]) => v.trim()).map(([k, v, shown]) => <Group key={k} gap={6} style={{ alignContent: 'flex-start' }}><Text size="sm" c="dimmed">{`${k}:`}</Text><Text size="sm" component="div">{shown ?? v}</Text></Group>)}
      </SimpleGrid>
      {place && (
        <Text size="sm">
          <a href={`https://www.openstreetmap.org/?mlat=${place.lat}&mlon=${place.lon}#map=17/${place.lat}/${place.lon}`} target="_blank" rel="noreferrer">{t('dev.lastPlace')}</a>
          {` · ${fmt.relative(place.at)}`}
        </Text>
      )}
      <KtFieldset legend={t('dev.canDo')}>
        <Table>
          <Table.Tbody>
            {(s.capabilities ?? []).map((c) => (
              <Table.Tr key={c.feature}>
                <Table.Td><Text size="sm">{names.get(c.feature) ?? c.feature}</Text></Table.Td>
                <Table.Td>{c.available ? <Badge size="sm" color="green" variant="light">{t('dev.yes')}</Badge> : <Text size="xs" c="dimmed">{c.reason || t('dev.no')}</Text>}</Table.Td>
              </Table.Tr>
            ))}
            {!s.capabilities?.length && <Table.Tr><Table.Td><Text size="sm" c="dimmed">{t('common.empty')}</Text></Table.Td></Table.Tr>}
          </Table.Tbody>
        </Table>
      </KtFieldset>
    </Stack>
  );
}

export interface Message { title: string; body: string; fullScreen: boolean }

/** What to write in a message to a device. Call `sent` to empty it for the next one. */
export function MessageForm({ onSend, sending, disabled }: { onSend: (m: Message, sent: () => void) => void; sending?: boolean; disabled?: boolean }) {
  const { t } = useTranslation();
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [full, setFull] = useState(false);
  return (
    <Stack gap="xs">
      <TextInput label={t('dev.messageTitle')} value={title} maxLength={100} onChange={(e) => setTitle(e.currentTarget.value)} />
      <Textarea label={t('dev.messageBody')} value={body} maxLength={1000} autosize minRows={2} onChange={(e) => setBody(e.currentTarget.value)} />
      <Group>
        <Switch {...info('fullScreen', t('dev.fullScreen'))} checked={full} onChange={(e) => setFull(e.currentTarget.checked)} />
        <Button loading={sending} disabled={disabled || !body.trim()} onClick={() => onSend({ title, body, fullScreen: full }, () => { setTitle(''); setBody(''); })}>{t('dev.send')}</Button>
      </Group>
    </Stack>
  );
}

/** One-tap commands, a message, the override PIN, and ways to stop managing the device. */
export function DeviceActionsPanel({ id, name, os }: { id: string; name: string; os: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const admin = !!useMe().data?.isAdmin;
  const confirm = useConfirm();
  const qc = useQueryClient();
  const send = useSend(id);
  const status = useDeviceStatus(id);
  const [minutes, setMinutes] = useState('15');
  const [password, setPassword] = useState('');
  const [pin, setPin] = useState<Schemas['OverridePIN'] | null>(null);
  const show = useMutation({ mutationFn: () => unwrap(api.GET('/api/v1/devices/{id}/pin', { params: { path: { id } } })), onSuccess: setPin, onError: failed });
  const rotate = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/devices/{id}/pin/rotate', { params: { path: { id } } })), onSuccess: setPin, onError: failed });
  const end = async (kind: 'offboard' | 'wipe') => {
    const wipe = kind === 'wipe';
    if (await confirm({ title: t(wipe ? 'dev.wipe' : 'dev.offboard'), body: t(wipe ? 'dev.wipeBody' : 'dev.offboardBody'), typed: name, confirmLabel: t(wipe ? 'dev.wipe' : 'dev.offboard'), danger: true })) send.mutate({ kind });
  };
  const forget = async () => {
    try {
      const p = await unwrap(api.GET('/api/v1/devices/{id}/pin', { params: { path: { id } } }));
      if (!(await confirm({ title: t('dev.forget'), body: t('dev.forgetBody', { pin: p.pin }), typed: p.pin, confirmLabel: t('dev.forget'), danger: true }))) return;
      await unwrap(api.DELETE('/api/v1/devices/{id}', { params: { path: { id }, query: { pin: p.pin } } }));
      notifications.show({ message: t('f.deleted'), color: 'green' });
      void qc.invalidateQueries();
    } catch (e) {
      failed(e);
    }
  };
  const quick = (['lock', 'unlock_screen', 'locate', 'update_app'] as const).filter((k) => works(k, os));
  return (
    <Stack>
      {can('devices.command', id) && (
        <>
          <Group gap="xs">{quick.map((k) => <Button key={k} variant="light" size="compact-md" onClick={() => send.mutate({ kind: k })}>{t(`dev.cmd.${k}`)}</Button>)}</Group>
          <KtFieldset legend={t('dev.pause')}>
            <Group align="flex-start" className="kt-row">
              <Select {...info('pauseFor', t('dev.pauseFor'))} data={['5', '15', '30', '60', '90'].map((m) => ({ value: m, label: fmt.duration(Number(m) * 60) }))} value={minutes} onChange={(v) => v && setMinutes(v)} allowDeselect={false} />
              <Button onClick={() => send.mutate({ kind: 'pause_restrictions', payload: { minutes: Number(minutes) } })}>{t('dev.pause')}</Button>
              <Button variant="default" onClick={() => send.mutate({ kind: 'resume_restrictions' })}>{t('dev.resume')}</Button>
            </Group>
          </KtFieldset>
          {status.data && status.data.os !== 'ios' && (
            <KtFieldset legend={t('vol.title')}>
              <VolumeForm limits={[limitOf(status.data)]} sending={send.isPending} onSend={(payload) => send.mutate({ kind: 'set_volume', payload })} />
            </KtFieldset>
          )}
          <KtFieldset legend={t('dev.message')}>
            <MessageForm onSend={(payload, sent) => send.mutate({ kind: 'message', payload }, { onSuccess: sent })} />
          </KtFieldset>
          {admin && (
            <KtFieldset legend={t('dev.lockPassword')}>
              <Text size="xs" c="dimmed">{t('dev.lockPasswordHint')}</Text>
              <Group align="flex-start" className="kt-row">
                <PasswordInput label={t('f.password')} value={password} autoComplete="new-password" onChange={(e) => setPassword(e.currentTarget.value)} style={{ flex: 1 }} />
                <Button variant={password ? 'filled' : 'light'} onClick={async () => { if (password || (await confirm({ title: t('dev.clearPassword'), body: name, confirmLabel: t('dev.clearPassword'), danger: true }))) send.mutate({ kind: 'set_lock_password', payload: { password } }, { onSuccess: () => setPassword('') }); }}>{t(password ? 'dev.setPassword' : 'dev.clearPassword')}</Button>
              </Group>
            </KtFieldset>
          )}
        </>
      )}
      {can('devices.pin', id) && (
        <KtFieldset legend={t('dev.pin')}>
          <Text size="xs" c="dimmed">{t('dev.pinHint')}</Text>
          <Group>
            {pin ? <Text ff="monospace" fz="xl" fw={700}>{pin.pin}</Text> : <Button variant="light" onClick={() => show.mutate()} loading={show.isPending}>{t('dev.showPin')}</Button>}
            <Button variant="default" onClick={() => rotate.mutate()} loading={rotate.isPending}>{t('dev.newPin')}</Button>
          </Group>
        </KtFieldset>
      )}
      {(can('devices.remove', id) || can('devices.erase', id)) && (
        <KtFieldset legend={t('dev.stop')}>
          <Group>
            {can('devices.remove', id) && <Button color="red" variant="light" onClick={() => void end('offboard')}>{t('dev.offboard')}</Button>}
            {can('devices.erase', id) && <Button color="red" onClick={() => void end('wipe')}>{t('dev.wipe')}</Button>}
            {can('devices.remove', id) && can('devices.pin', id) && <Button color="red" variant="subtle" onClick={() => void forget()}>{t('dev.forget')}</Button>}
          </Group>
        </KtFieldset>
      )}
    </Stack>
  );
}

const shotUrl = (id: string) => `/api/v1/screenshots/${id}`;

function Screenshots({ id }: { id: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const [asked, setAsked] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const shots = useQuery({ queryKey: ['screenshots', id], queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/screenshots', { params: { path: { id } } })) });
  const take = useMutation({ mutationFn: () => sendCommand(id, 'screenshot'), onSuccess: (c) => { setSelected(null); setAsked(c.id); }, onError: failed });
  const answer = useAnswer(id, asked).data;
  const status = answer?.status;
  useEffect(() => { if (status === 'done') void qc.invalidateQueries({ queryKey: ['screenshots', id] }); }, [status, id, qc]);
  const items = shots.data ?? [];
  const current = items.find((s) => s.id === selected) ?? items[0];
  const remove = async () => {
    if (!current || !(await confirm({ title: t('dev.deleteShot'), confirmLabel: t('common.delete'), danger: true }))) return;
    try {
      await unwrap(api.DELETE('/api/v1/screenshots/{id}', { params: { path: { id: current.id } } }));
      void qc.invalidateQueries({ queryKey: ['screenshots', id] });
    } catch (e) {
      failed(e);
    }
  };
  return (
    <KtFieldset legend={t('dev.screenshots')}>
      <Stack>
        <Group justify="space-between">
          <Text size="xs" c="dimmed">{t('dev.childSees')}</Text>
          <Button loading={take.isPending || (!!asked && !ended(status))} onClick={() => take.mutate()}>{t('dev.takeShot')}</Button>
        </Group>
        {status === 'failed' && <Alert color="red">{(answer?.result as { error?: string } | undefined)?.error ?? t('files.failed')}</Alert>}
        {current ? (
          <Stack gap={4} align="center">
            <Image src={shotUrl(current.id)} alt={fmt.dateTime(current.takenAt)} mah={520} fit="contain" radius="sm" />
            <Group gap="xs">
              <Text size="xs" c="dimmed">{fmt.dateTime(current.takenAt)}</Text>
              {can('screenshots.delete', id) && <Button size="compact-xs" variant="subtle" color="red" onClick={() => void remove()}>{t('common.delete')}</Button>}
            </Group>
          </Stack>
        ) : <Text size="sm" c="dimmed">{t('common.empty')}</Text>}
        {items.length > 1 && (
          <SimpleGrid cols={{ base: 4, sm: 8 }} spacing="xs">
            {items.map((s) => (
              <UnstyledButton key={s.id} aria-label={fmt.dateTime(s.takenAt)} onClick={() => setSelected(s.id)} style={{ outline: s.id === current?.id ? '2px solid var(--mantine-primary-color-filled)' : undefined, borderRadius: 4 }}>
                <Image src={shotUrl(s.id)} alt="" loading="lazy" h={72} fit="cover" radius="xs" />
              </UnstyledButton>
            ))}
          </SimpleGrid>
        )}
      </Stack>
    </KtFieldset>
  );
}

export function DeviceScreenPanel({ id }: { id: string }) {
  const { t } = useTranslation();
  const can = useCan();
  return (
    <Stack>
      <KtFieldset legend={t('dev.live')}>
        <Stack align="flex-start">
          <Button variant="light" leftSection={<IconExternalLink size={16} />} onClick={() => openScreen(id)}>{t('dev.openScreen')}</Button>
          <Text size="xs" c="dimmed">{t(can('devices.control', id) ? 'dev.controlHint' : 'dev.childSees')}</Text>
        </Stack>
      </KtFieldset>
      <Screenshots id={id} />
    </Stack>
  );
}

/** The device's own WireGuard tunnel. The private key is never shown again. */
export function DeviceNetworkPanel({ id }: { id: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const qc = useQueryClient();
  const [config, setConfig] = useState('');
  const q = useQuery({ queryKey: ['wireguard', id], queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/wireguard', { params: { path: { id } } })) });
  const save = useMutation({
    mutationFn: (v: string) => unwrap(api.PUT('/api/v1/devices/{id}/wireguard', { params: { path: { id } }, body: { config: v } })),
    onSuccess: () => { setConfig(''); void qc.invalidateQueries({ queryKey: ['wireguard', id] }); notifications.show({ message: t('common.saved'), color: 'green' }); },
    onError: failed,
  });
  return (
    <KtFieldset legend={t('dev.wireguard')}>
      <Stack gap="xs">
        <Text size="xs" c="dimmed">{t('dev.wireguardHint')}</Text>
        {q.data?.configured && <Text size="sm">{t('dev.wireguardSet', { when: fmt.dateTime(q.data.updatedAt) })}</Text>}
        {can('devices.edit', id) && (
          <>
            <KtTextarea rule={rules.wireguard} {...info('wireguardConfig', t('dev.wireguardConfig'))} value={config} onChange={(e) => setConfig(e.currentTarget.value)} autosize minRows={6} maxRows={16} styles={{ input: { fontFamily: 'monospace' } }} />
            <Group>
              <Button disabled={!config.trim() || !!rules.wireguard(config)} loading={save.isPending} onClick={() => save.mutate(config)}>{t('common.save')}</Button>
              {q.data?.configured && <Button variant="light" color="red" onClick={() => save.mutate('')}>{t('dev.wireguardRemove')}</Button>}
            </Group>
          </>
        )}
      </Stack>
    </KtFieldset>
  );
}
