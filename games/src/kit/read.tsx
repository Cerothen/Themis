import type { ComponentChildren } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import { bridge } from './host';
import { cx } from './ui';

/*
 * Reading aloud, with each word lit up on the screen while it is said, so that a child learns which
 * word is which. A reading is a list of parts, each a text as it stands on the screen.
 */

const SIGNS: Record<string, string> = { '−': 'minus', '+': 'plus', '×': 'times', '÷': 'divided by', '=': 'equals', '<': 'less than', '>': 'more than', '?': 'what', '?,': 'what,', x: 'ex', mm: 'millimetres', cm: 'centimetres', m: 'metres', km: 'kilometres', g: 'grams', kg: 'kilograms', mL: 'millilitres', L: 'litres', 'km/h': 'kilometres per hour', '°C': 'degrees' };
/** A word as a voice should say it: maths signs as words. */
export const sayWord = (w: string): string => SIGNS[w] ?? (/^[A-Za-z]+[.,]$/.test(w) && SIGNS[w.slice(0, -1)] ? sayWord(w.slice(0, -1)) + w.slice(-1) : null) ?? w.replace(/(\d)[−-](?=\d)/g, '$1 minus ').replace(/−/g, 'minus ').replace(/¢/g, ' cents');

const split = (text: string) => text.split(/\s+/).filter(Boolean);
const bare = (w: string) => w.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');

/** The words of a phrase in a part: its first and last place, or null. */
export function within(part: string, phrase: string): [number, number] | null {
  const all = split(part).map(bare), some = split(phrase).map(bare).filter(Boolean);
  for (let i = 0; some.length && i + some.length <= all.length; i++) if (some.every((w, k) => all[i + k] === w)) return [i, i + some.length - 1];
  return null;
}

/** What to say for some parts, and where each word of them starts in it. */
export function script(parts: string[]) {
  let text = '';
  const words: { at: number; part: string; word: number }[] = [];
  for (const part of parts) {
    if (text) text += /[.?!:,]$/.test(text) ? ' ' : '. ';
    split(part).forEach((w, word) => {
      if (word) text += ' ';
      words.push({ at: text.length, part, word });
      text += sayWord(w);
    });
  }
  return { text, words };
}

let now: { part: string; word: number } | null = null;
let turn = 0;
const watchers = new Set<() => void>();
const light = (w: typeof now) => { now = w; watchers.forEach((f) => f()); };
function useNow() {
  const [, again] = useState(0);
  useEffect(() => {
    const f = () => again((n) => n + 1);
    watchers.add(f);
    return () => { watchers.delete(f); };
  }, []);
  return now;
}

/** Reads the parts aloud. */
export function read(parts: string[], rate = 1) {
  const b = bridge();
  if (!b) return;
  const { text, words } = script(parts), mine = ++turn;
  let told = false, timer = 0;
  // Some voices don't tell which word they are at: then it is guessed from how long the words are.
  const guess = (i: number) => {
    if (mine !== turn || told || i >= words.length) return;
    light(words[i]);
    const length = (words[i + 1]?.at ?? text.length) - words[i].at;
    timer = window.setTimeout(() => guess(i + 1), (130 + length * 62) / rate);
  };
  timer = window.setTimeout(() => guess(0), 450);
  const end = () => { if (mine === turn) { clearTimeout(timer); light(null); } };
  b.speak(text, {
    rate,
    onWord: (start) => {
      if (mine !== turn) return;
      if (!told) { told = true; clearTimeout(timer); }
      let i = words.length - 1;
      while (i > 0 && words[i].at > start) i--;
      light(words[i]);
    },
  }).then(end, end);
}

/**
 * A text whose words light up as they are read. `hole` takes the place of its "?" on its own. A text
 * that is a piece of a longer one names it in `of`, with the number of words before it.
 */
export function Read({ text, hole, of = text, from = 0 }: { text: string; hole?: ComponentChildren; of?: string; from?: number }) {
  const at = useNow();
  let i = from;
  return (
    <>
      {text.split(/(\s+)/).map((w, k) => {
        if (!w) return w;
        if (/^\s+$/.test(w)) { i++; return w; }
        const lit = at?.part === of && at.word === i;
        return <span key={k} class={cx('w', lit && 'lit')}>{hole && /^\?,?$/.test(w) ? <>{hole}{w.slice(1)}</> : w}</span>;
      })}
    </>
  );
}

/** Whether the word at this place of a longer text is being read right now. */
export function useWord(of: string, word: number) {
  const at = useNow();
  return at?.part === of && at.word === word;
}

/** Whether these words are being read right now, on their own or inside a longer text. */
export function useSaid(phrase: string) {
  const at = useNow();
  if (!at) return false;
  if (at.part === phrase) return true;
  const span = within(at.part, phrase);
  return !!span && at.word >= span[0] && at.word <= span[1];
}
