import { Alert, Button, Chip, Group, Loader, Menu, Stack, Text, Textarea } from '@mantine/core';
import { IconKeyboard } from '@tabler/icons-react';
import { useEffect, useMemo, useRef, useState, type PointerEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { info } from '../help/help';
import { fromKey, inputQueue, MAX_TEXT, type LiveInput, type Mod } from '../lib/remoteKeys';
import { failed, sendCommand, useAnswer, useDeviceStatus } from './DeviceWindow';

/** Pictures missed in a row before the screen counts as quiet. */
const QUIET = 10;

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

/** Watches the screen about once a second. Sharing starts on connect and stops when this closes. */
export function LiveSession({ id, control, onClose }: { id: string; control: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const [command, setCommand] = useState<string | null>(null);
  const [src, setSrc] = useState<string | null>(null);
  const [quiet, setQuiet] = useState(0);
  const answer = useAnswer(id, src ? null : command).data;
  const refused = answer?.status === 'failed' ? ((answer.result as { error?: string } | undefined)?.error ?? t('files.failed')) : null;
  // A new function on every draw; the session must not restart for it.
  const closing = useRef(onClose);
  closing.current = onClose;
  useEffect(() => {
    let stopped = false;
    let shown: string | null = null;
    let timer: ReturnType<typeof setTimeout>;
    const stop = () => void sendCommand(id, 'stop_live_share').catch(() => {});
    sendCommand(id, 'start_live_share', { control }).then((c) => (stopped ? stop() : setCommand(c.id))).catch((e) => { if (!stopped) { failed(e); closing.current(); } });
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
      if (old) setTimeout(() => URL.revokeObjectURL(old), 5000);
    };
    const next = async () => {
      try {
        const r = await fetch(`/api/v1/devices/${id}/live`, { cache: 'no-store' });
        if (!r.ok) throw new Error(String(r.status));
        await show(await r.blob());
        if (!stopped) setQuiet(0);
      } catch {
        if (!stopped) setQuiet((n) => n + 1);
      }
      if (!stopped) timer = setTimeout(() => void next(), 1000);
    };
    void next();
    return () => {
      stopped = true;
      clearTimeout(timer);
      if (shown) URL.revokeObjectURL(shown);
      stop();
    };
  }, [id, control]);

  const input = useMemo(() => inputQueue((v) => unwrap(api.POST('/api/v1/devices/{id}/live/input', { params: { path: { id } }, body: v })), failed), [id]);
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
  const picture = <img src={src ?? undefined} alt={t('dev.live')} draggable={false} style={{ display: 'block', maxHeight: 600, maxWidth: '100%', borderRadius: 4, userSelect: 'none' }} />;
  return (
    <Stack align="center">
      {refused && <Alert color="red" w="100%">{refused}</Alert>}
      {!src && !refused && <Group gap="xs"><Loader size="sm" /><Text size="sm" c="dimmed">{t('files.waiting')}</Text></Group>}
      {src && !control && picture}
      {src && control && (
        <div style={{ position: 'relative', borderRadius: 4, maxWidth: '100%' }}>
          {picture}
          <KeyboardAndMouse label={t('dev.controlArea')} onDown={(e) => { down.current = { ...at(e), at: Date.now() }; }} onUp={up} onInput={input} onText={paste} />
        </div>
      )}
      {src && quiet > QUIET && <Text size="xs" c="orange">{t('dev.liveQuiet')}</Text>}
      <Group gap="xs" justify="center">
        {control && src && (['back', 'home', 'recents', 'notifications'] as const).map((k) => <Button key={k} size="xs" variant="default" onClick={() => input({ kind: k })}>{t(`dev.key.${k}`)}</Button>)}
        {control && src && <SpecialKeys id={id} input={input} />}
        <Button size="xs" color="red" variant="light" onClick={onClose}>{t('dev.disconnect')}</Button>
      </Group>
      {control && src && <TypeText onSend={paste} />}
      <Text size="xs" c="dimmed">{t(control ? 'dev.controlHint' : 'dev.childSees')}</Text>
    </Stack>
  );
}

/**
 * An unseen text box over the picture. It takes the mouse, and the keyboard while it has the focus:
 * being a real text box, it also gets accents, other scripts, a phone's keyboard and paste.
 */
function KeyboardAndMouse({ label, onDown, onUp, onInput, onText }: { label: string; onDown: (e: PointerEvent<HTMLElement>) => void; onUp: (e: PointerEvent<HTMLElement>) => void; onInput: (v: LiveInput) => void; onText: (text: string) => void }) {
  const ref = useRef<HTMLTextAreaElement>(null);
  useEffect(() => ref.current?.focus({ preventScroll: true }), []);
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
function SpecialKeys({ id, input }: { id: string; input: (v: LiveInput) => void }) {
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
    <Menu position="top" withinPortal zIndex={1000}>
      <Menu.Target><Button size="xs" variant="default" leftSection={<IconKeyboard size={14} />}>{t('dev.specialKeys')}</Button></Menu.Target>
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
