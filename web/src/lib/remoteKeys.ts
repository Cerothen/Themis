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

/**
 * Sends input one after another, because requests that overtake each other would mix up the letters.
 * Letters typed while one is on its way go together in the next.
 */
export function inputQueue(send: (v: LiveInput) => Promise<unknown>, failed: (e: unknown) => void) {
  const waiting: LiveInput[] = [];
  let busy = false;
  const pump = async () => {
    if (busy) return;
    busy = true;
    for (let v = waiting.shift(); v; v = waiting.shift()) {
      try {
        await send(v);
      } catch (e) {
        waiting.length = 0; // what comes after would land in the wrong place
        failed(e);
      }
    }
    busy = false;
  };
  return (v: LiveInput) => {
    const last = waiting.at(-1);
    if (v.kind === 'text' && last?.kind === 'text' && last.text!.length + v.text!.length <= MAX_TEXT) waiting[waiting.length - 1] = { ...last, text: last.text! + v.text! };
    else waiting.push(v);
    void pump();
  };
}
