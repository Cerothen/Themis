import { Alert, Badge, Button, Group, Image, Loader, PasswordInput, Select, SimpleGrid, Stack, Switch, Table, Text, Textarea, TextInput, UnstyledButton } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState, type PointerEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan, useCapabilities, useMe } from '../api/hooks';
import { info } from '../help/help';
import { KtTextarea } from '../kit/KtInput';
import { rules } from '../lib/validate';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { useRegistryText } from '../lib/registryText';
import { KtFieldset } from '../kit/KtFieldset';
import { useGamePackages } from './GamePlay';
import { KtTierBadge } from '../kit/KtTierBadge';
import { minAndroid } from '../kit/support';
import { useFormat } from '../lib/format';

const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
const sendCommand = (id: string, kind: string, payload?: unknown) => unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id } }, body: { kind, payload } }));
const ended = (s?: string) => s === 'done' || s === 'failed' || s === 'cancelled';

/** Sends commands and says whether each one went out now or waits for the device. */
export function useSend(id: string) {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: (v: { kind: string; payload?: unknown }) => sendCommand(id, v.kind, v.payload),
    onSuccess: (c) => notifications.show({ message: t(c.status === 'queued' ? 'dev.queued' : 'dev.sent'), color: 'green' }),
    onError: failed,
  });
}

/** Follows one command until the device has answered it. */
function useAnswer(id: string, command: string | null) {
  return useQuery({
    queryKey: ['device-command', id, command],
    enabled: !!command,
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands/{command}', { params: { path: { id, command: command! } } })),
    refetchInterval: (q) => (ended(q.state.data?.status) ? false : 1500),
  });
}

/** A device stops ringing by itself after this long. */
const RING_MS = 5 * 60_000;

/** The buttons a parent wants at hand whatever tab is open: wake, sync, and ring or stop ringing. */
export function DeviceFooter({ id }: { id: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const qc = useQueryClient();
  const command = can('devices.command');
  const send = useSend(id);
  const recent = useQuery({ queryKey: ['device-commands', id], enabled: command, queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands', { params: { path: { id } } })), refetchInterval: 15_000 });
  const wake = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/devices/{id}/wake', { params: { path: { id } } })),
    onSuccess: (r) => notifications.show({ message: r.result === 'failed' ? `${t('dev.wakeResult.failed')} ${r.error ?? ''}` : t(`dev.wakeResult.${r.result}`), color: r.result === 'failed' ? 'red' : r.result === 'no_target' ? 'yellow' : 'green' }),
    onError: failed,
  });
  if (!command) return null;
  // Ringing is known from the last ring or stop, also one sent from another browser.
  const last = (recent.data ?? []).filter((c) => c.kind === 'ring' || c.kind === 'stop_ring').sort((a, b) => b.createdAt.localeCompare(a.createdAt))[0];
  const since = last?.ackedAt ?? last?.createdAt;
  const ringing = last?.kind === 'ring' && last.status !== 'failed' && last.status !== 'cancelled' && (!last.ackedAt || Date.now() - Date.parse(since!) < RING_MS);
  const ring = () => send.mutate({ kind: ringing ? 'stop_ring' : 'ring' }, { onSuccess: () => void qc.invalidateQueries({ queryKey: ['device-commands', id] }) });
  return (
    <Group gap="xs">
      <Button variant="light" size="compact-md" loading={wake.isPending} onClick={() => wake.mutate()}>{t('dev.wakeNow')}</Button>
      <Button variant="light" size="compact-md" onClick={() => send.mutate({ kind: 'sync' })}>{t('dev.syncNow')}</Button>
      <Button variant={ringing ? 'filled' : 'light'} color={ringing ? 'red' : undefined} size="compact-md" onClick={ring}>{t(ringing ? 'dev.cmd.stop_ring' : 'dev.cmd.ring')}</Button>
    </Group>
  );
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
export const useDeviceStatus = (id?: string | null) => useQuery({
  queryKey: ['device-status', id],
  enabled: !!id,
  queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/status', { params: { path: { id: id! } } })),
  refetchInterval: 30_000,
});

/** Everything the device reports about itself. */
export function DeviceStatusPanel({ id }: { id: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const word = useRegistryText();
  const caps = useCapabilities();
  const q = useDeviceStatus(id);
  const key = useQuery({ queryKey: ['signing-key'], queryFn: () => unwrap(api.GET('/api/v1/signing-key')) });
  const packages = useGamePackages();
  const s = q.data;
  if (!s) return <Loader size="sm" />;
  const tooNew = s.webEngine ? (packages.data ?? []).filter((g) => (g.versions?.[0]?.manifest.minChrome ?? 0) > s.webEngine!).map((g) => g.versions![0].manifest.name) : [];
  const names = new Map((caps.data?.features ?? []).map((f) => [f.id, f.name]));
  const place = s.location;
  const rows: [string, string][] = [
    [t('f.model'), `${s.manufacturer} ${s.model}`],
    [t('f.os'), s.os === 'android' && s.sdk ? minAndroid(s.sdk) : `${t(`os.${s.os}`)} ${s.osVersion}`],
    [t('f.agentVersion'), s.agentVersion],
    [t('dev.webEngine'), s.webEngine ? `Chrome ${s.webEngine}` : ''],
    [t('dev.battery'), s.battery === undefined ? '' : `${s.battery}%`],
    [t('dev.timezone'), s.timezone],
    [t('f.number'), s.phoneNumber ?? ''],
    [t('f.enrolled'), fmt.dateTime(s.enrolledAt)],
    [t('f.lastSeen'), fmt.relative(s.lastSeenAt)],
    [t('f.nextCheckin'), s.connection === 'asleep' && s.nextCheckinAt ? fmt.dateTime(s.nextCheckinAt) : ''],
    [t('dev.wake'), t(`dev.wakeBy_${s.wake ?? 'none'}`)],
    [t('dev.rulesAt'), fmt.relative(s.lastRulesAt)],
    [t('dev.uploadAt'), fmt.relative(s.lastUploadAt)],
    [t('dev.app'), s.now?.appLabel || s.now?.package || ''],
    [t('dev.timeLeft'), s.now?.remainingSeconds === undefined ? '' : fmt.duration(s.now.remainingSeconds)],
  ];
  return (
    <Stack>
      <Group gap="xs">
        <Badge color={s.connection === 'online' ? 'green' : s.connection === 'asleep' ? 'blue' : 'gray'}>{t(`dev.conn.${s.connection}`)}</Badge>
        <KtTierBadge tier={s.controlTier} label={word(caps.data?.tiers?.find((x) => x.id === s.controlTier)?.name ?? '')} />
      </Group>
      {s.silentSince && <Alert color="orange">{t('dev.silent', { when: fmt.relative(s.silentSince) })}</Alert>}
      {s.signedBy && key.data && s.signedBy !== key.data.fingerprint && <Alert color="orange">{t('ops.otherKeyDevice')}</Alert>}
      {tooNew.length > 0 && <Alert color="yellow">{t('dev.gamesTooNew', { games: tooNew.join(', ') })}</Alert>}
      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="xs">
        {rows.filter(([, v]) => v.trim()).map(([k, v]) => <Group key={k} gap={6}><Text size="sm" c="dimmed">{`${k}:`}</Text><Text size="sm">{v}</Text></Group>)}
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

/** One-tap commands, a message, the override PIN, and ways to stop managing the device. */
export function DeviceActionsPanel({ id, name }: { id: string; name: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const admin = !!useMe().data?.isAdmin;
  const confirm = useConfirm();
  const qc = useQueryClient();
  const send = useSend(id);
  const [minutes, setMinutes] = useState('15');
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [full, setFull] = useState(false);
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
  const quick = ['lock', 'unlock_screen', 'locate', 'update_app'] as const;
  return (
    <Stack>
      {can('devices.command') && (
        <>
          <Group gap="xs">{quick.map((k) => <Button key={k} variant="light" size="compact-md" onClick={() => send.mutate({ kind: k })}>{t(`dev.cmd.${k}`)}</Button>)}</Group>
          <KtFieldset legend={t('dev.pause')}>
            <Group align="flex-start" className="kt-row">
              <Select {...info('pauseFor', t('dev.pauseFor'))} data={['5', '15', '30', '60', '90'].map((m) => ({ value: m, label: fmt.duration(Number(m) * 60) }))} value={minutes} onChange={(v) => v && setMinutes(v)} allowDeselect={false} />
              <Button onClick={() => send.mutate({ kind: 'pause_restrictions', payload: { minutes: Number(minutes) } })}>{t('dev.pause')}</Button>
              <Button variant="default" onClick={() => send.mutate({ kind: 'resume_restrictions' })}>{t('dev.resume')}</Button>
            </Group>
          </KtFieldset>
          <KtFieldset legend={t('dev.message')}>
            <Stack gap="xs">
              <TextInput label={t('dev.messageTitle')} value={title} maxLength={100} onChange={(e) => setTitle(e.currentTarget.value)} />
              <Textarea label={t('dev.messageBody')} value={body} maxLength={1000} autosize minRows={2} onChange={(e) => setBody(e.currentTarget.value)} />
              <Group>
                <Switch {...info('fullScreen', t('dev.fullScreen'))} checked={full} onChange={(e) => setFull(e.currentTarget.checked)} />
                <Button disabled={!body.trim()} onClick={() => send.mutate({ kind: 'message', payload: { title, body, fullScreen: full } }, { onSuccess: () => { setTitle(''); setBody(''); } })}>{t('dev.send')}</Button>
              </Group>
            </Stack>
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
      {can('devices.pin') && (
        <KtFieldset legend={t('dev.pin')}>
          <Text size="xs" c="dimmed">{t('dev.pinHint')}</Text>
          <Group>
            {pin ? <Text ff="monospace" fz="xl" fw={700}>{pin.pin}</Text> : <Button variant="light" onClick={() => show.mutate()} loading={show.isPending}>{t('dev.showPin')}</Button>}
            <Button variant="default" onClick={() => rotate.mutate()} loading={rotate.isPending}>{t('dev.newPin')}</Button>
          </Group>
        </KtFieldset>
      )}
      {(can('devices.remove') || can('devices.erase')) && (
        <KtFieldset legend={t('dev.stop')}>
          <Group>
            {can('devices.remove') && <Button color="red" variant="light" onClick={() => void end('offboard')}>{t('dev.offboard')}</Button>}
            {can('devices.erase') && <Button color="red" onClick={() => void end('wipe')}>{t('dev.wipe')}</Button>}
            {can('devices.remove') && can('devices.pin') && <Button color="red" variant="subtle" onClick={() => void forget()}>{t('dev.forget')}</Button>}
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
              {can('screenshots.delete') && <Button size="compact-xs" variant="subtle" color="red" onClick={() => void remove()}>{t('common.delete')}</Button>}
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

/** Watches the screen about once a second. Sharing starts on connect and stops when this closes. */
function LiveSession({ id, control, onClose }: { id: string; control: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const [command, setCommand] = useState<string | null>(null);
  const [src, setSrc] = useState<string | null>(null);
  const [quiet, setQuiet] = useState(0);
  const answer = useAnswer(id, src ? null : command).data;
  const refused = answer?.status === 'failed' ? ((answer.result as { error?: string } | undefined)?.error ?? t('files.failed')) : null;
  useEffect(() => {
    let stopped = false;
    let url: string | null = null;
    let timer: ReturnType<typeof setTimeout>;
    const stop = () => void sendCommand(id, 'stop_live_share').catch(() => {});
    sendCommand(id, 'start_live_share', { control }).then((c) => (stopped ? stop() : setCommand(c.id))).catch((e) => { if (!stopped) { failed(e); onClose(); } });
    const next = async () => {
      try {
        const r = await fetch(`/api/v1/devices/${id}/live`, { cache: 'no-store' });
        if (stopped) return;
        if (r.ok) {
          const fresh = URL.createObjectURL(await r.blob());
          if (url) URL.revokeObjectURL(url);
          url = fresh;
          setSrc(fresh);
          setQuiet(0);
        } else setQuiet((n) => n + 1);
      } catch {
        setQuiet((n) => n + 1);
      }
      if (!stopped) timer = setTimeout(() => void next(), 1000);
    };
    void next();
    return () => {
      stopped = true;
      clearTimeout(timer);
      if (url) URL.revokeObjectURL(url);
      stop();
    };
    // onClose is a new function on every draw; the session must not restart for it.
  }, [id, control]);

  const input = (v: Schemas['LiveInput']) => void unwrap(api.POST('/api/v1/devices/{id}/live/input', { params: { path: { id } }, body: v })).catch(failed);
  const down = useRef<{ x: number; y: number; at: number } | null>(null);
  const at = (e: PointerEvent<HTMLImageElement>) => {
    const b = e.currentTarget.getBoundingClientRect();
    const part = (v: number) => Math.min(1, Math.max(0, v));
    return { x: part((e.clientX - b.left) / b.width), y: part((e.clientY - b.top) / b.height) };
  };
  const up = (e: PointerEvent<HTMLImageElement>) => {
    const d = down.current;
    down.current = null;
    if (!d) return;
    const p = at(e);
    const ms = Date.now() - d.at;
    if (Math.hypot(p.x - d.x, p.y - d.y) > 0.02) input({ kind: 'swipe', x: d.x, y: d.y, x2: p.x, y2: p.y, durationMs: Math.min(3000, Math.max(100, ms)) });
    else input({ kind: ms > 500 ? 'long_press' : 'tap', x: d.x, y: d.y });
  };
  return (
    <Stack align="center">
      {refused && <Alert color="red" w="100%">{refused}</Alert>}
      {!src && !refused && <Group gap="xs"><Loader size="sm" /><Text size="sm" c="dimmed">{t('files.waiting')}</Text></Group>}
      {src && (
        <img src={src} alt={t('dev.live')} draggable={false} style={{ maxHeight: 600, maxWidth: '100%', borderRadius: 4, userSelect: 'none', touchAction: control ? 'none' : 'auto', cursor: control ? 'pointer' : 'default' }}
          onPointerDown={control ? (e) => { e.preventDefault(); down.current = { ...at(e), at: Date.now() }; } : undefined} onPointerUp={control ? up : undefined} />
      )}
      {src && quiet > 10 && <Text size="xs" c="orange">{t('dev.liveQuiet')}</Text>}
      <Group gap="xs">
        {control && src && (['back', 'home', 'recents', 'notifications'] as const).map((k) => <Button key={k} size="xs" variant="default" onClick={() => input({ kind: k })}>{t(`dev.key.${k}`)}</Button>)}
        <Button size="xs" color="red" variant="light" onClick={onClose}>{t('dev.disconnect')}</Button>
      </Group>
      <Text size="xs" c="dimmed">{t(control ? 'dev.controlHint' : 'dev.childSees')}</Text>
    </Stack>
  );
}

export function DeviceScreenPanel({ id }: { id: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const [live, setLive] = useState<'view' | 'control' | null>(null);
  return (
    <Stack>
      <KtFieldset legend={t('dev.live')}>
        {live ? <LiveSession id={id} control={live === 'control'} onClose={() => setLive(null)} /> : (
          <Group>
            <Button variant="light" onClick={() => setLive('view')}>{t('dev.watch')}</Button>
            {can('devices.control') && <Button variant="light" onClick={() => setLive('control')}>{t('dev.control')}</Button>}
          </Group>
        )}
      </KtFieldset>
      <Screenshots id={id} />
    </Stack>
  );
}

/** Installed apps, which can be suspended or removed. */
export function DeviceAppsPanel({ id }: { id: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const confirm = useConfirm();
  const send = useSend(id);
  const [all, setAll] = useState(false);
  const q = useQuery({ queryKey: ['device-apps', id], queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/apps', { params: { path: { id } } })) });
  const remove = async (a: Schemas['DevicesInstalledApp']) => {
    if (await confirm({ title: t('dev.uninstall'), body: a.label || a.package, confirmLabel: t('dev.uninstall'), danger: true })) send.mutate({ kind: 'uninstall_app', payload: { package: a.package } });
  };
  const command = can('devices.command');
  return (
    <Stack>
      <Switch label={t('dev.backgroundApps')} checked={all} onChange={(e) => setAll(e.currentTarget.checked)} />
      <KtDataTable
        rows={(q.data ?? []).filter((a) => all || a.launchable)}
        id={(a) => a.package}
        loading={q.isLoading}
        columns={[
          { key: 'label', title: t('f.name'), card: 'title', filter: 'text', value: (a) => a.label || a.package, render: (a) => <Group gap={6} wrap="nowrap"><Image src={`/api/v1/apps/${encodeURIComponent(a.package)}/icon`} alt="" loading="lazy" w={24} h={24} /><span>{a.label || a.package}</span></Group> },
          { key: 'package', title: t('f.packageName'), card: 'kv', filter: 'text', value: (a) => a.package },
          { key: 'version', title: t('ops.version'), card: 'kv', value: (a) => a.version ?? '' },
          { key: 'system', title: t('dev.system'), card: 'badge', filter: 'select', value: (a) => (a.system ? t('dev.system') : '') },
        ]}
        actions={command ? [
          { label: t('dev.suspend'), onClick: (a) => send.mutate({ kind: 'suspend_app', payload: { package: a.package } }) },
          { label: t('dev.unsuspend'), onClick: (a) => send.mutate({ kind: 'unsuspend_app', payload: { package: a.package } }) },
          { label: t('dev.uninstall'), color: 'red', onClick: (a) => void remove(a) },
        ] : undefined}
      />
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
        {can('devices.edit') && (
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
