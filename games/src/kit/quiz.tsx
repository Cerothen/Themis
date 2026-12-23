import { type Game, game, type ViewProps } from './game';
import type { Grade } from './grades';
import type { Rng } from './rng';
import { Figure, Pies, type FigureSpec } from './figure';
import { Read, useSaid, within } from './read';
import { Things, type ThingsSpec } from './things';
import { Button, cx, Drag, Keypad, Split } from './ui';

/** A question with one answer, tapped from a few choices or typed. */
export interface Quiz {
  /** With a "?" that stands for the answer, the answer appears in its place. */
  text: string;
  answer: string;
  choices?: string[];
  figure?: FigureSpec;
  /** The answer may be below zero. */
  sign?: boolean;
  /** What to do, above a text that doesn't say it. */
  ask?: string;
  /** Read aloud instead of the text. */
  say?: string | string[];
  /** A picture for a choice. */
  pictures?: Record<string, string>;
  /** Things to count, or to take away. */
  things?: ThingsSpec;
  /** Two fractions (parts, of how many) shown as cakes. */
  pies?: [number, number][];
}

const value = (t: string) => t.trim().replace('−', '-');
export const same = (a: string, b: string) => value(a) === value(b) || (/\d/.test(a) && /^-?\d*\.?\d*$/.test(value(a)) && Number(value(a)) === Number(value(b)));

const HOLE = /(?<=^|\s)\?(?=\s|,|$)/;
/** Whether the "?" is a place to fill in rather than the end of a sentence. */
const hasBlank = (q: Quiz) => HOLE.test(q.text);
/** Choices that are words, and not numbers, signs or pictures. */
const wordy = (c: string) => /[a-z]/i.test(c);

/** One answer to choose: tapped, or dragged into the blank when there is one. It lights up while it is read. */
function Choice({ c, i, blank, picture, chosen, live, onPick }: { c: string; i: number; blank: boolean; picture?: string; chosen: boolean; live: boolean; onPick: () => void }) {
  const said = useSaid(c) && wordy(c);
  const inside = picture ? <><b class="picture">{picture}</b>{c}</> : c;
  if (blank) return <Drag kind={cx('btn pick', `in${i}`, !live && chosen && 'on')} disabled={!live} onTap={onPick} onDrop={(to) => { if (to === 'blank') onPick(); }}>{inside}</Drag>;
  return <Button kind={cx(`in${i}`, said && 'said', !live && chosen && 'on', picture && 'pictured')} onTap={onPick}>{inside}</Button>;
}

function View({ p, s, set, finish, live }: ViewProps<Quiz, string>) {
  const blank = hasBlank(p);
  const hole = <span class="blank" data-drop="blank">{s || '\u00a0'}</span>;
  const text = blank && <div class={cx('equation', p.text.length > 16 && 'small', !/[\w<>]/.test(p.text) && 'icons')}><Read text={p.text} hole={hole} /></div>;
  const board = p.figure ? <Figure f={p.figure} /> : p.things && <Things {...p.things} />;
  if (p.choices) {
    const buttons = (
      <div class={cx('choices', !p.pictures && p.choices.some((c) => c.length > 3 && wordy(c)) && 'words')}>
        {p.choices.map((c, i) => <Choice key={c} c={c} i={i} blank={blank} picture={p.pictures?.[c]} chosen={c === s} live={live} onPick={() => finish(c)} />)}
      </div>
    );
    return board ? <Split board={board}>{text}{buttons}</Split> : <>{p.pies && <Pies pies={p.pies} />}{text}{buttons}</>;
  }
  const box = !blank && <div class="equation small typed">{hole}</div>;
  return (
    <Split board={board || text || box}>
      <div class="entry">{board && (text || box)}<Keypad value={s} onChange={set} sign={p.sign} /></div>
    </Split>
  );
}

/** What is read aloud: the question, and then the choices that are words and not in it already. */
function script(p: Quiz): string[] {
  const say = typeof p.say === 'string' ? [p.say] : p.say ?? [...(p.ask ? [p.ask] : []), p.text];
  return [...say, ...(p.choices ?? []).filter((c) => wordy(c) && !say.some((t) => within(t, c)))];
}

/** A number as the keypad could have typed it: whole, not too long, and below zero only where that can be. */
export const typed = (v: number, sign?: boolean) => {
  const n = Number(v.toFixed(8));
  return Number.isInteger(n) && Math.abs(n) < 1e9 && (sign || n >= 0) ? num(n) : null;
};

/** Makes a game of a function that draws questions. */
export function quiz(make: (r: Rng, g: Grade) => Quiz, more: Partial<Game<Quiz, string>> = {}) {
  return game<Quiz, string>({
    make,
    begin: () => '',
    check: (p, s) => same(s, p.answer),
    solve: (p) => p.answer,
    prompt: (p) => p.text,
    title: (p) => p.ask,
    say: script,
    answer: (p) => p.answer,
    given: (_, s) => s,
    ready: (p, s) => (p.choices ? null : /\d/.test(s)),
    place: (p) => (p.choices ? undefined : (_, v) => typed(v, p.sign)),
    ownPrompt: (p) => hasBlank(p) && !p.ask,
    View,
    ...more,
  });
}

/** The answer and three near it, in any order. */
export function near(answer: number, negatives: boolean, r: Rng): string[] {
  const out = new Set([answer]);
  for (let spread = 1; out.size < 4; spread++) {
    const c = answer + r.int(-spread, spread);
    if (negatives || c >= 0) out.add(c);
  }
  return r.shuffle([...out]).map(num);
}

/** A number as it is written: with a real minus sign. */
export const num = (v: number) => String(v).replace('-', '−');

/** A question whose answer is a number, with choices for the youngest. */
export const number = (text: string, answer: number, g: Grade, r: Rng, more: Partial<Quiz> = {}): Quiz =>
  ({ text, answer: num(answer), choices: g.choices ? near(answer, g.negatives, r) : undefined, sign: g.negatives, ...more });
