import { ActionIcon, Alert, Button, Center, Chip, Group, Menu, Paper, Popover, Stack, Switch, Text, Textarea, Tooltip } from '@mantine/core';
import { useFullscreenDocument, useViewportSize } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconArrowLeft, IconBell, IconCursorText, IconDeviceDesktopOff, IconEye, IconHome, IconKeyboard, IconMaximize, IconMinimize, IconPlayerPause, IconPlayerPlay, IconPlugConnectedX, IconPlugOff, IconSquares, IconVolume, IconVolumeOff } from '@tabler/icons-react';
import { useEffect, useMemo, useRef, useState, type CSSProperties, type PointerEvent, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ApiError } from '../api/client';
import { useLiveEvents } from '../app/live';
import { Waiting } from '../brand/Brand';
import { codeFor } from '../api/errors';
import { useCan } from '../api/hooks';
import { info } from '../help/help';
import { BAR, fitScreen } from '../lib/fitScreen';
import { readSound, SoundPlayer } from '../lib/liveSound';
import { useConfirm } from '../kit/KtConfirm';
import { fromKey, inputTo, MAX_TEXT, type LiveInput, type Mod } from '../lib/remoteKeys';
import { failed, sendCommand, useAnswer, useDeviceStatus } from './DeviceWindow';

/** Without a picture for so long the device counts as quiet: one with a still screen repeats it every 3 seconds. */
const QUIET_MS = 9_000;
/** How long a device gets to start again before it is asked once more. */
const AGAIN_MS = 20_000;
/** A device with sound on tells so every 2 seconds, also when nothing plays. */
const SILENT_MS = 8_000;
/** A window nobody touches ends the session, which would keep the device's screen on. */
const IDLE_MS = 30 * 60_000;
/** Between two tries to connect, at first and at most. */
const RETRY_MS = 1_000;
const RETRY_MAX_MS = 30_000;
/** The pictures of this time make the rate shown. */
const RATE_MS = 3_000;

/** Who watches a device: how many, the name of whoever is in control, if that is this viewer, and if the rules are paused for it. */
interface Room { viewers: number; controller?: string; mine: boolean; paused: boolean }

/** Why there is nothing to see: the device isn't connected, its screen is off, or neither. */
type Dark = 'away' | 'off' | null;

/** Keys that a browser keeps for itself, or that a phone's keyboard doesn't have. */
const KEYS = ['enter', 'tab', 'escape', 'backspace', 'delete', 'up', 'down', 'left', 'right', 'home', 'end', 'page_up', 'page_down'] as const;
const WINDOWS_KEYS = [...KEYS, 'win', 'f1', 'f2', 'f3', 'f4', 'f5', 'f11'] as const;
/** Written the way they stand on a keyboard, with what each does on Windows. */
const COMBOS: { id: string; key: LiveInput['key']; mods: Mod[] }[] = [
  { id: 'security', key: 'delete', mods: ['ctrl', 'alt'] },
  { id: 'taskManager', key: 'escape', mods: ['ctrl', 'shift'] },
  { id: 'switch', key: 'tab', mods: ['alt'] },
  { id: 'closeProgram', key: 'f4', mods: ['alt'] },
  { id: 'run', key: 'r', mods: ['win'] },
  { id: 'copy', key: 'c', mods: ['ctrl'] },
  { id: 'paste', key: 'v', mods: ['ctrl'] },
];

/**
 * A live view: one connection that brings every picture as soon as the server has it and takes input
 * the other way. Sharing starts at once and stops when the caller goes away. When a device stops
 * sending, it is asked to start again. Taking control or giving it up goes on with the same session,
 * and so does sound, which is off until it is asked for. The server knows who is in control, one viewer at
 * most, and whether the rules are paused for it; the device ends that pause itself when control ends.
 */
function useLive(id: string, want: boolean, dark: Dark, onClose: () => void, onNoControl: () => void) {
  const { t } = useTranslation();
  const [size, setSize] = useState({ w: 0, h: 0 });
  const [command, setCommand] = useState<string | null>(null);
  const [src, setSrc] = useState<string | null>(null);
  const [quiet, setQuiet] = useState(false);
  const [rate, setRate] = useState(0);
  const [sound, setSound] = useState(false);
  const [noSound, setNoSound] = useState(false);
  /** Who watches and who is in control, as the server says; null before it did. */
  const [room, setRoom] = useState<Room | null>(null);
  const viewer = useRef('');
  /** The next request for control takes it away from whoever has it. */
  const over = useRef(false);
  /** Plays while sound is on; heard is when the device last sent some, or that nothing plays. */
  const speaker = useRef<{ player: SoundPlayer; heard: number }>(undefined);
  const answer = useAnswer(id, src && !quiet ? null : command).data;
  const refused = answer?.status === 'failed' ? ((answer.result as { error?: string } | undefined)?.error ?? t('files.failed')) : null;
  const answered = useRef<string>(undefined);
  answered.current = answer?.status;
  // A new function on every draw; the session must not restart for it.
  const closing = useRef(onClose);
  closing.current = onClose;
  const noControl = useRef(onNoControl);
  noControl.current = onNoControl;
  const controls = useRef(want);
  controls.current = want;
  const isDark = useRef(dark);
  isDark.current = dark;
  const restart = useRef<() => Promise<void>>(undefined);
  const socket = useRef<WebSocket>(undefined);
  const words = useRef(t); // new once the language has loaded
  words.current = t;
  useEffect(() => {
    let stopped = false;
    let shown: string | null = null;
    let good = Date.now();
    let asked = 0;
    let moved = Date.now();
    let times: number[] = [];
    let mine = false;
    const name = crypto.getRandomValues(new Uint32Array(4)).join('-');
    viewer.current = name;
    const abort = new AbortController();
    const visible = () => new Promise<void>((r) => {
      if (!document.hidden) return r();
      document.addEventListener('visibilitychange', () => r(), { once: true, signal: abort.signal });
    });
    const here = () => { moved = Date.now(); };
    for (const e of ['pointermove', 'pointerdown', 'keydown'] as const) window.addEventListener(e, here, { signal: abort.signal, passive: true });
    const stop = () => void sendCommand(id, 'stop_live_share', { viewer: name }).catch(() => {});
    // A closed tab runs no clean-up; this request outlives it.
    window.addEventListener('pagehide', () => {
      void fetch(`/api/v1/devices/${id}/commands`, { method: 'POST', keepalive: true, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ kind: 'stop_live_share', payload: { viewer: name } }) });
    }, { signal: abort.signal });
    const start = () => {
      asked = Date.now();
      const control = controls.current;
      const takeOver = control && over.current;
      over.current = false;
      // Not a word about sound that is off here: somebody else may be listening.
      return sendCommand(id, 'start_live_share', { control, viewer: name, ...(takeOver && { takeOver }), ...(speaker.current && { sound: true }) }).then((c) => (stopped ? stop() : setCommand(c.id)), (e: unknown) => {
        // Whoever is on the device can't be controlled, but watching still works.
        if (stopped || !control || !(e instanceof ApiError) || e.status !== 409) throw e;
        failed(e);
        noControl.current();
      });
    };
    restart.current = start;
    /** Shows a picture only once it is complete, so that a broken or late one never takes the place of the last. */
    const show = async (picture: Blob) => {
      const url = URL.createObjectURL(picture);
      const img = new Image();
      img.src = url;
      try {
        await img.decode();
      } catch (e) {
        URL.revokeObjectURL(url);
        throw e;
      }
      if (stopped) return URL.revokeObjectURL(url);
      const old = shown;
      shown = url;
      setSrc(url);
      setSize((was) => (was.w === img.naturalWidth && was.h === img.naturalHeight ? was : { w: img.naturalWidth, h: img.naturalHeight }));
      if (old) setTimeout(() => URL.revokeObjectURL(old), 1000);
    };
    /** Shows a picture and asks for the next, which a page in the background doesn't. */
    const take = async (ws: WebSocket, picture: Blob) => {
      try {
        await show(picture);
        if (stopped) return;
        good = Date.now();
        setQuiet(false);
        times = [...times.filter((at) => at > good - RATE_MS), good];
        setRate(Math.round((times.length * 1000) / RATE_MS));
      } catch { /* half a picture; the next one will do */ }
      await visible();
      if (ws.readyState === WebSocket.OPEN) ws.send('{"type":"next"}');
    };
    let retry: ReturnType<typeof setTimeout> | undefined;
    let wait = RETRY_MS;
    let again = false;
    const connect = () => {
      const ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/v1/devices/${id}/live/ws?viewer=${name}`);
      let last = Promise.resolve();
      socket.current = ws;
      ws.binaryType = 'arraybuffer';
      ws.onopen = () => {
        wait = RETRY_MS;
        // After a break the server may have ended control, or started anew itself.
        if (again && controls.current) void start().catch(() => {});
        again = true;
        if (speaker.current) ws.send('{"type":"sound","on":true}');
      };
      ws.onmessage = (e: MessageEvent<ArrayBuffer | string>) => {
        const { data } = e;
        if (typeof data !== 'string') {
          const sound = readSound(data);
          // One after the other, so that none overtakes another.
          if (!sound) last = last.then(() => take(ws, new Blob([data])));
          else if (speaker.current) {
            speaker.current.heard = Date.now();
            speaker.current.player.play(sound);
          }
        } else {
          const m = JSON.parse(data) as { type: 'input_failed'; error?: string } | ({ type: 'state' } & Room);
          if (m.type === 'state') {
            if (mine && !m.mine && m.controller && controls.current) {
              const t = words.current;
              notifications.show({ message: t('dev.controlTaken', { name: m.controller }), color: 'yellow', autoClose: 10_000 });
              noControl.current();
            }
            mine = m.mine;
            setRoom(m);
          }
          if (m.type === 'input_failed') failed(new ApiError(409, codeFor(409, m.error), m.error ?? ''));
        }
      };
      ws.onclose = () => {
        if (stopped) return;
        setRoom(null);
        retry = setTimeout(() => void visible().then(() => { if (!stopped) connect(); }), wait);
        wait = Math.min(wait * 2, RETRY_MAX_MS);
      };
    };
    const check = setInterval(() => {
      if (document.hidden) return;
      if (Date.now() - moved > IDLE_MS) {
        const t = words.current;
        notifications.show({ message: t('dev.liveIdle'), color: 'yellow', autoClose: false });
        return closing.current();
      }
      setNoSound(!!speaker.current && Date.now() - speaker.current.heard > SILENT_MS);
      if (Date.now() - good > QUIET_MS) {
        setQuiet(true);
        // A screen that is off stays so while nobody is in control.
        if (isDark.current === 'off' && !controls.current) return;
        // The device ended the session or lost its network. A request that still waits for it is enough.
        if (Date.now() - asked > AGAIN_MS && answered.current !== 'queued' && answered.current !== 'failed') void start().catch(() => {});
      }
    }, 1000);
    start().catch((e) => { if (!stopped) { failed(e); closing.current(); } });
    connect();
    return () => {
      stopped = true;
      abort.abort();
      clearInterval(check);
      clearTimeout(retry);
      socket.current?.close();
      if (shown) URL.revokeObjectURL(shown);
      speaker.current?.player.close();
      speaker.current = undefined;
      setSound(false);
      setRoom(null);
      stop();
    };
  }, [id]);
  // The device goes on sharing and only changes what it allows and what it tells the child.
  const told = useRef(want);
  useEffect(() => {
    if (told.current === want) return;
    told.current = want;
    void restart.current?.().catch(failed);
  }, [want]);

  // The screen came on or the device is back: it may have ended the session meanwhile.
  const wasDark = useRef(dark);
  useEffect(() => {
    if (wasDark.current && !dark) void restart.current?.().catch(() => {});
    wasDark.current = dark;
  }, [dark]);

  const toggleSound = () => {
    const on = !speaker.current;
    speaker.current?.player.close();
    speaker.current = on ? { player: new SoundPlayer(), heard: Date.now() } : undefined;
    setSound(on);
    setNoSound(false);
    if (socket.current?.readyState === WebSocket.OPEN) socket.current.send(JSON.stringify({ type: 'sound', on }));
    void sendCommand(id, 'start_live_share', { control: controls.current, viewer: viewer.current, sound: on }).catch(failed);
  };

  const pauseRules = (pause: boolean) => void sendCommand(id, 'start_live_share', { control: true, viewer: viewer.current, pause }).catch(failed);
  const takeOver = () => { over.current = true; };

  const input = useMemo(() => inputTo(() => socket.current, failed), []);
  const down = useRef<{ x: number; y: number; at: number } | null>(null);
  const at = (e: PointerEvent<HTMLElement>) => {
    const b = e.currentTarget.getBoundingClientRect();
    const part = (v: number) => Math.min(1, Math.max(0, v));
    return { x: part((e.clientX - b.left) / b.width), y: part((e.clientY - b.top) / b.height) };
  };
  const up = (e: PointerEvent<HTMLElement>) => {
    const d = down.current;
    down.current = null;
    if (!d) return;
    const p = at(e);
    const ms = Date.now() - d.at;
    if (Math.hypot(p.x - d.x, p.y - d.y) > 0.02) input({ kind: 'swipe', x: d.x, y: d.y, x2: p.x, y2: p.y, durationMs: Math.min(3000, Math.max(100, ms)) });
    else input({ kind: ms > 500 ? 'long_press' : 'tap', x: d.x, y: d.y });
  };
  const paste = (text: string) => {
    for (let i = 0; i < text.length; i += MAX_TEXT) input({ kind: 'text', text: text.slice(i, i + MAX_TEXT) });
  };
  return { src, size, quiet, rate, refused, sound, noSound, toggleSound, room, control: want && !!room?.mine, pauseRules, takeOver, input, paste, up, down: (e: PointerEvent<HTMLElement>) => { down.current = { ...at(e), at: Date.now() }; } };
}
type Live = ReturnType<typeof useLive>;


/** The picture, which takes mouse and keyboard while in control. */
function LivePicture({ live, control, style }: { live: Live; control: boolean; style: CSSProperties }) {
  const { t } = useTranslation();
  const picture = <img src={live.src ?? undefined} alt={t('dev.live')} draggable={false} style={{ display: 'block', borderRadius: 4, userSelect: 'none', ...style }} />;
  if (!control) return picture;
  return (
    <div style={{ position: 'relative', borderRadius: 4, maxWidth: '100%' }}>
      {picture}
      <KeyboardAndMouse label={t('dev.controlArea')} onDown={live.down} onUp={live.up} onInput={live.input} onText={live.paste} />
    </div>
  );
}

const KEYS_BELOW = ['back', 'home', 'recents', 'notifications'] as const;
const KEY_ICONS = { back: IconArrowLeft, home: IconHome, recents: IconSquares, notifications: IconBell };

/** The live screen in a tab of its own, as large as the window allows. */
export function LiveScreenPage({ id, viewOnly, onViewOnly }: { id: string; viewOnly: boolean; onViewOnly: (v: boolean) => void }) {
  const { t } = useTranslation();
  // This tab has no shell, which listens for them elsewhere: they tell at once that the screen went off or came on.
  useLiveEvents();
  const may = useCan()('devices.control', id);
  const [open, setOpen] = useState(true);
  const name = useDeviceStatus(id).data?.name;
  useEffect(() => { if (name) document.title = name; }, [name]);
  return open ? <LiveScreen id={id} want={may && !viewOnly} onViewOnly={may ? onViewOnly : undefined} onClose={() => setOpen(false)} /> : (
    <Center h="100dvh"><Stack align="center"><Text>{t('dev.liveEnded')}</Text><Button onClick={() => setOpen(true)}>{t('dev.connect')}</Button></Stack></Center>
  );
}

/** Says over the last picture why no new one comes, and what helps. The mouse still reaches the picture below. */
function Nothing({ why, windows, waking, may }: { why: 'away' | 'off'; windows: boolean; waking: boolean; may: boolean }) {
  const { t } = useTranslation();
  // A computer says "off" when it is locked or nobody is signed in, which control can't change.
  const locked = why === 'off' && windows;
  const title = why === 'away' ? t('dev.notConnected') : locked ? t('dev.screenLocked') : t('dev.screenOff');
  const hint = why === 'away' ? (waking ? t('dev.notConnectedWaking') : t('dev.notConnectedHint'))
    : locked ? t('dev.screenLockedHint') : waking ? t('dev.screenOffWaking') : may ? t('dev.screenOffHint') : t('dev.screenOffWait');
  const Icon = why === 'away' ? IconPlugConnectedX : IconDeviceDesktopOff;
  return (
    <Center p="md" style={{ position: 'absolute', inset: 0, pointerEvents: 'none' }}>
      <Paper role="status" aria-label={title} withBorder shadow="md" p="lg" maw={420}>
        <Stack align="center" gap="xs">
          <Icon size={40} color="var(--mantine-color-dimmed)" />
          <Text fw={600} ta="center">{title}</Text>
          <Text size="sm" ta="center" c="dimmed">{hint}</Text>
        </Stack>
      </Paper>
    </Center>
  );
}

/** Without [onViewOnly] the person may only watch. */
function LiveScreen({ id, want, onViewOnly, onClose }: { id: string; want: boolean; onViewOnly?: (v: boolean) => void; onClose: () => void }) {
  const { t } = useTranslation();
  const status = useDeviceStatus(id).data;
  const dark: Dark = !status ? null : status.connection !== 'online' ? 'away' : status.now?.state === 'screen_off' ? 'off' : null;
  const live = useLive(id, want, dark, onClose, () => onViewOnly?.(true));
  const { room, control } = live;
  const view = useViewportSize();
  const { toggle, fullscreen } = useFullscreenDocument();
  const { src, size, refused, input } = live;
  // Pictures that still arrive are newer than what is known about the connection.
  const nothing = dark === 'away' && src && !live.quiet ? null : dark;
  const can = status?.capabilities?.find((c) => c.feature === 'screen.live_sound');
  /** Why there is no sound, or null. */
  const noSound = !status || can?.available ? null : can ? t('dev.soundCannot', { reason: can.reason }) : t('dev.soundOldApp');
  const confirm = useConfirm();
  const mayPause = useCan()('devices.command', id);
  const canPause = status?.capabilities?.find((c) => c.feature === 'screen.live_pause');
  /** Why the rules can't be paused from here, or null. */
  const noPause = !status || canPause?.available ? null : canPause ? t('dev.livePauseCannot', { reason: canPause.reason }) : t('dev.livePauseOldApp');
  const pause = async () => {
    if (await confirm({ title: t('dev.livePauseTitle'), body: t('dev.livePauseText', { name: status?.name ?? '' }), confirmLabel: t('dev.pause') })) live.pauseRules(true);
  };
  const viewOnly = async (on: boolean) => {
    // Whoever is in control loses it only to somebody who was asked.
    if (!on && room?.controller && !room.mine) {
      if (!(await confirm({ title: t('dev.takeOverTitle'), body: t('dev.takeOverText', { name: room.controller }), confirmLabel: t('dev.takeOver') }))) return;
      live.takeOver();
    }
    onViewOnly?.(on);
  };
  const watching = room && [t('dev.viewers', { n: room.viewers }), room.controller && (room.mine ? t('dev.youControl') : t('dev.controls', { name: room.controller }))].filter(Boolean).join(' ');
  const fit = fitScreen(view.width, view.height, size.w, size.h);
  const side = fit.bar === 'side';
  const button = (label: string, icon: ReactNode, onClick?: () => void, color = 'gray', hint = label) => (
    <Tooltip key={label} label={hint} position={side ? 'left' : 'top'} multiline maw={260}>
      <ActionIcon size="lg" variant="subtle" color={color} aria-label={label} title={hint === label ? undefined : hint} data-disabled={!onClick || undefined} aria-disabled={!onClick || undefined} onClick={onClick}>{icon}</ActionIcon>
    </Tooltip>
  );
  return (
    <div style={{ position: 'fixed', inset: 0, display: 'flex', flexDirection: side ? 'row' : 'column', overflow: 'hidden', background: 'var(--mantine-color-body)' }}>
      <div style={{ position: 'relative', flex: 1, minWidth: 0, minHeight: 0, display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center' }}>
        {refused && <Alert color="red">{refused}</Alert>}
        {!src && !refused && !nothing && <Waiting>{t('files.waiting')}</Waiting>}
        {src && <LivePicture live={live} control={control} style={{ width: fit.w, height: fit.h, opacity: nothing ? 0.25 : undefined }} />}
        {nothing && <Nothing why={nothing} windows={status?.os === 'windows'} waking={nothing === 'away' ? status?.state === 'waking' : want && !refused} may={!!onViewOnly && !want} />}
      </div>
      <div role="toolbar" aria-label={t('dev.live')} aria-orientation={side ? 'vertical' : 'horizontal'}
        style={{ flex: 'none', [side ? 'width' : 'height']: BAR, display: 'flex', flexDirection: side ? 'column' : 'row', alignItems: 'center', justifyContent: 'safe center', gap: 4, overflow: 'auto' }}>
        {onViewOnly && (
          <Tooltip label={t('dev.viewOnlyHint')} position={side ? 'left' : 'top'} multiline maw={260}>
            <label style={{ flex: 'none', display: 'flex', flexDirection: 'column', alignItems: 'center', gap: 2, width: BAR, cursor: 'pointer' }}>
              <Switch size="xs" checked={!want} onChange={(e) => void viewOnly(e.currentTarget.checked)} />
              <Text span fz={10} lh={1.1} ta="center">{t('dev.viewOnly')}</Text>
            </label>
          </Tooltip>
        )}
        {control && KEYS_BELOW.map((k) => { const I = KEY_ICONS[k]; return button(t(`dev.key.${k}`), <I size={20} />, () => input({ kind: k })); })}
        {control && <SpecialKeys id={id} input={input} side={side}>{<ActionIcon size="lg" variant="subtle" color="gray" aria-label={t('dev.specialKeys')} title={t('dev.specialKeys')}><IconKeyboard size={20} /></ActionIcon>}</SpecialKeys>}
        {control && (
          <Popover position={side ? 'left' : 'top'} width={360} withArrow trapFocus>
            <Popover.Target><ActionIcon size="lg" variant="subtle" color="gray" aria-label={t('dev.typeText')} title={t('dev.typeText')}><IconCursorText size={20} /></ActionIcon></Popover.Target>
            <Popover.Dropdown><TypeText onSend={live.paste} /></Popover.Dropdown>
          </Popover>
        )}
        {control && mayPause && (room?.paused ? button(t('dev.resume'), <IconPlayerPlay size={20} />, () => live.pauseRules(false), 'orange', t('dev.livePaused'))
          : button(t('dev.pause'), <IconPlayerPause size={20} />, noPause ? undefined : () => void pause(), 'gray', noPause ?? t('dev.livePauseHint')))}
        {live.sound ? button(t('dev.soundOff'), <IconVolume size={20} />, live.toggleSound, live.noSound ? 'orange' : 'var(--mantine-primary-color-filled)', live.noSound ? t('dev.soundMissing') : undefined)
          : button(t('dev.soundOn'), <IconVolumeOff size={20} />, noSound ? undefined : live.toggleSound, 'gray', noSound ?? t('dev.soundHint'))}
        {document.fullscreenEnabled && button(t('dev.fullScreen'), fullscreen ? <IconMinimize size={20} /> : <IconMaximize size={20} />, () => void toggle())}
        {button(t('dev.disconnect'), <IconPlugOff size={20} />, onClose, 'red')}
        {watching && (
          <Tooltip label={watching} position={side ? 'left' : 'top'} multiline maw={260}>
            <Group role="status" aria-label={watching} title={watching} gap={2} wrap="nowrap" c={room.controller && !room.mine ? 'orange' : 'dimmed'} style={{ flex: 'none' }}><IconEye size={16} /><Text span size="xs">{room.viewers}</Text></Group>
          </Tooltip>
        )}
        {src && <Text size="xs" ta="center" c={live.quiet ? 'orange' : 'dimmed'} title={live.quiet ? t('dev.liveQuiet') : t('dev.liveRate', { count: Math.max(1, live.rate) })}>{live.quiet ? '…' : `${Math.max(1, live.rate)}/s`}</Text>}
      </div>
    </div>
  );
}

/**
 * An unseen text box over the picture. It takes the mouse, and the keyboard while it has the focus:
 * being a real text box, it also gets accents, other scripts, a phone's keyboard and paste.
 */
function KeyboardAndMouse({ label, onDown, onUp, onInput, onText }: { label: string; onDown: (e: PointerEvent<HTMLElement>) => void; onUp: (e: PointerEvent<HTMLElement>) => void; onInput: (v: LiveInput) => void; onText: (text: string) => void }) {
  const ref = useRef<HTMLTextAreaElement>(null);
  useEffect(() => ref.current?.focus({ preventScroll: true }), []);
  const scroll = useRef(onInput);
  scroll.current = onInput;
  useEffect(() => {
    const e = ref.current!;
    let sum = 0;
    let at = { x: 0, y: 0 };
    let timer: ReturnType<typeof setTimeout> | undefined;
    // React listens passively, which would let the page behind scroll too.
    const wheel = (v: WheelEvent) => {
      v.preventDefault();
      const b = e.getBoundingClientRect();
      at = { x: Math.min(1, Math.max(0, (v.clientX - b.left) / b.width)), y: Math.min(1, Math.max(0, (v.clientY - b.top) / b.height)) };
      sum += v.deltaMode === 0 ? v.deltaY / 100 : v.deltaMode === 1 ? v.deltaY / 3 : v.deltaY;
      timer ??= setTimeout(() => {
        timer = undefined;
        const notches = Math.max(-20, Math.min(20, Math.trunc(sum)));
        if (!notches) return;
        sum -= notches;
        scroll.current({ kind: 'scroll', ...at, notches });
      }, 150);
    };
    e.addEventListener('wheel', wheel, { passive: false });
    return () => { clearTimeout(timer); e.removeEventListener('wheel', wheel); };
  }, []);
  const flush = (e: HTMLTextAreaElement) => {
    const text = e.value;
    e.value = '';
    if (text) onText(text);
  };
  return (
    // Escape goes to the device too: the marked attribute keeps the window from closing.
    <textarea ref={ref} aria-label={label} data-mantine-stop-propagation="true" spellCheck={false} autoComplete="off" autoCorrect="off" autoCapitalize="off"
      style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', opacity: 0, resize: 'none', cursor: 'pointer', touchAction: 'none', fontSize: 16 }}
      onContextMenu={(e) => e.preventDefault()}
      onPointerDown={onDown} onPointerUp={onUp}
      onInput={(e) => { if (!(e.nativeEvent as InputEvent).isComposing) flush(e.currentTarget); }}
      onCompositionEnd={(e) => flush(e.currentTarget)}
      onKeyDown={(e) => {
        const v = e.nativeEvent.isComposing ? null : fromKey(e.nativeEvent);
        if (!v) return;
        e.preventDefault();
        e.stopPropagation();
        onInput(v);
      }} />
  );
}

/** Keys and combinations by click. On Windows any key can be pressed with Ctrl, Alt, Shift or the Windows key held. */
function SpecialKeys({ id, input, side, children }: { id: string; input: (v: LiveInput) => void; side?: boolean; children: ReactNode }) {
  const { t } = useTranslation();
  const windows = useDeviceStatus(id).data?.os === 'windows';
  const [held, setHeld] = useState<string[]>([]);
  const press = (key: LiveInput['key'], mods: Mod[]) => {
    input({ kind: 'key', key, ...(mods.length ? { mods } : {}) });
    setHeld([]);
  };
  const name = (k: string) => (/^f\d+$/.test(k) ? k.toUpperCase() : t(`dev.pressKey.${k}`));
  const chord = (key: string, mods: string[]) => [...mods, key].map((k) => (k.length === 1 ? k.toUpperCase() : name(k))).join(' + ');
  return (
    <Menu position={side ? 'left' : 'top'} withinPortal zIndex={1000}>
      <Menu.Target>{children}</Menu.Target>
      <Menu.Dropdown mah={420} style={{ overflowY: 'auto' }}>
        {windows && <Menu.Label>{t('dev.combinations')}</Menu.Label>}
        {windows && COMBOS.map((c) => <Menu.Item key={c.id} onClick={() => press(c.key, c.mods)} rightSection={<Text size="xs" c="dimmed">{t(`dev.combo.${c.id}`)}</Text>}>{chord(c.key!, c.mods)}</Menu.Item>)}
        <Menu.Label>{t('dev.keys')}</Menu.Label>
        {windows && (
          <Chip.Group multiple value={held} onChange={setHeld}>
            <Group gap={4} px="sm" pb="xs">{(['ctrl', 'alt', 'shift', 'win'] as const).map((m) => <Chip key={m} size="xs" value={m}>{name(m)}</Chip>)}</Group>
          </Chip.Group>
        )}
        <Group gap={4} px="xs" pb="xs" maw={320}>
          {(windows ? WINDOWS_KEYS : KEYS).map((k) => <Button key={k} size="compact-xs" variant="default" onClick={() => press(k, held as Mod[])}>{name(k)}</Button>)}
        </Group>
      </Menu.Dropdown>
    </Menu>
  );
}

/** A box to write or paste longer text in, which goes to the device as a whole. */
function TypeText({ onSend }: { onSend: (text: string) => void }) {
  const { t } = useTranslation();
  const [text, setText] = useState('');
  const send = () => { onSend(text); setText(''); };
  return (
    <Group w="100%" align="flex-end" wrap="nowrap">
      <Textarea {...info('typeText', t('dev.typeText'))} style={{ flex: 1 }} autosize minRows={1} maxRows={5} maxLength={MAX_TEXT} value={text} spellCheck={false} autoComplete="off"
        onChange={(e) => setText(e.currentTarget.value)} />
      <Button disabled={!text} onClick={send}>{t('dev.typeSend')}</Button>
    </Group>
  );
}
