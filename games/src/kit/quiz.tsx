import { type Game, game, type ViewProps } from './game';
import type { Grade } from './grades';
import type { Rng } from './rng';
import { Figure, Pies, type FigureSpec } from './figure';
import { Button, cx, Keypad, Split } from './ui';

/** A question with one answer, tapped from a few choices or typed. */
export interface Quiz {
  /** With a "?" that stands for the answer, the answer appears in its place. */
  text: string;
  answer: string;
  choices?: string[];
  figure?: FigureSpec;
  /** The answer may be below zero. */
  sign?: boolean;
  say?: string;
  /** Two fractions (parts, of how many) shown as cakes. */
  pies?: [number, number][];
}

const value = (t: string) => t.trim().replace('−', '-');
export const same = (a: string, b: string) => value(a) === value(b) || (/\d/.test(a) && /^-?\d*\.?\d*$/.test(value(a)) && Number(value(a)) === Number(value(b)));

const HOLE = /(?<=^|\s)\?(?=\s|,|$)/;
/** Whether the "?" is a place to fill in rather than the end of a sentence. */
const hasBlank = (q: Quiz) => HOLE.test(q.text);

function View({ p, s, set, finish, live }: ViewProps<Quiz, string>) {
  const blank = hasBlank(p);
  const hole = <span class="blank">{s || '\u00a0'}</span>;
  const at = p.text.search(HOLE);
  const text = blank && <div class={cx('equation', p.text.length > 16 && 'small')}>{p.text.slice(0, at)}{hole}{p.text.slice(at + 1)}</div>;
  const figure = p.figure && <Figure f={p.figure} />;
  if (p.choices) {
    const words = p.choices.some((c) => c.length > 3 && !/^−?\d+$/.test(c));
    const buttons = <div class={cx('choices', words && 'words')}>{p.choices.map((c) => <Button key={c} kind={!live && c === s ? 'on' : undefined} onTap={() => finish(c)}>{c}</Button>)}</div>;
    return figure ? <Split board={figure}>{buttons}</Split> : <>{p.pies && <Pies pies={p.pies} />}{text}{buttons}</>;
  }
  const typed = !blank && <div class="equation small typed">{hole}</div>;
  return (
    <Split board={figure || text || typed}>
      <div class="entry">{figure && typed}<Keypad value={s} onChange={set} sign={p.sign} /></div>
    </Split>
  );
}

/** Makes a game of a function that draws questions. */
export function quiz(make: (r: Rng, g: Grade) => Quiz, more: Partial<Game<Quiz, string>> = {}) {
  return game<Quiz, string>({
    make,
    begin: () => '',
    check: (p, s) => same(s, p.answer),
    solve: (p) => p.answer,
    prompt: (p) => p.text,
    say: (p) => p.say ?? p.text,
    answer: (p) => p.answer,
    given: (_, s) => s,
    ready: (p, s) => (p.choices ? null : /\d/.test(s)),
    ownPrompt: hasBlank,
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
