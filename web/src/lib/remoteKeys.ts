import type { Schemas } from '../api/client';

export type LiveInput = Schemas['LiveInput'];
type Key = NonNullable<LiveInput['key']>;
export type Mod = NonNullable<LiveInput['mods']>[number];

/** What the browser calls the keys that have no letter. */
const NAMED: Record<string, Key> = {
  Enter: 'enter', Tab: 'tab', Escape: 'escape', Backspace: 'backspace', Delete: 'delete', Insert: 'insert',
  ArrowUp: 'up', ArrowDown: 'down', ArrowLeft: 'left', ArrowRight: 'right', Home: 'home', End: 'end', PageUp: 'page_up', PageDown: 'page_down',
};
export const MAX_TEXT = 4000;

type Pressed = Pick<KeyboardEvent, 'key' | 'code' | 'ctrlKey' | 'altKey' | 'shiftKey' | 'metaKey'> & { getModifierState?: (k: string) => boolean };

/** One key press of the parent as input for the device; null for text, which the browser puts together
 * itself (accents, other scripts, phone keyboards), and for what it keeps, such as paste. */
export function fromKey(e: Pressed): LiveInput | null {
  const typed = [...e.key].length === 1;
  // AltGr is reported as Ctrl and Alt together, though it only makes a character.
  if (typed && (e.getModifierState?.('AltGraph') || !(e.ctrlKey || e.altKey || e.metaKey))) return null;
  if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === 'v') return null;
  const f = /^F(\d+)$/.exec(e.key);
  const key = NAMED[e.key] ?? (f && Number(f[1]) <= 12 ? (e.key.toLowerCase() as Key) : e.key === ' ' ? 'space' : /^[a-z0-9]$/i.test(e.key) ? (e.key.toLowerCase() as Key) : /^Key[A-Z]$/.test(e.code) ? (e.code.slice(3).toLowerCase() as Key) : undefined);
  if (!key) return null;
  const mods = ([['ctrl', e.ctrlKey], ['alt', e.altKey], ['shift', e.shiftKey], ['win', e.metaKey]] as const).filter(([, on]) => on).map(([m]) => m);
  return { kind: 'key', key, ...(mods.length ? { mods } : {}) };
}

/** Letters typed within this time go together in one message. */
const TOGETHER_MS = 40;

/** Sends input over the live view's connection, in the order it was made. */
export function inputTo(socket: () => Pick<WebSocket, 'readyState' | 'send'> | undefined, failed: (e: unknown) => void) {
  let text = '';
  let timer: ReturnType<typeof setTimeout> | undefined;
  const send = (data: LiveInput) => {
    const ws = socket();
    if (ws?.readyState === WebSocket.OPEN) ws.send(JSON.stringify({ type: 'input', data }));
    else failed(new TypeError('not connected'));
  };
  const flush = () => {
    clearTimeout(timer);
    timer = undefined;
    if (text) send({ kind: 'text', text });
    text = '';
  };
  return (v: LiveInput) => {
    if (v.kind === 'text' && text.length + v.text!.length > MAX_TEXT) flush();
    if (v.kind === 'text') {
      text += v.text!;
      timer ??= setTimeout(flush, TOGETHER_MS);
      return;
    }
    flush();
    send(v);
  };
}
