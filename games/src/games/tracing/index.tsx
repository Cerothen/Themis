import { useMemo, useRef, useState } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import type { GradeKey } from '../../kit/grades';
import { haptic } from '../../kit/host';
import type { Rng } from '../../kit/rng';
import { Button, pointIn, Split, Svg, track } from '../../kit/ui';
import words from '../../kit/words.json';
import { arc, type P2, write } from './font';

/** near is how far from the line a finger may be. */
interface Puzzle { text: string; kind: 'line' | 'letter' | 'number' | 'word'; cursive: boolean; strokes: P2[][]; near: number }
/** What was drawn: one list of points for each time the finger was down. */
type State = P2[][];

const far = (a: P2, b: P2) => Math.hypot(a[0] - b[0], a[1] - b[1]);
/** Points every so far along a line, with its ends. */
function along(s: P2[], every: number): P2[] {
  const out = [s[0]];
  let left = every;
  for (let i = 1; i < s.length; i++) {
    const d = far(s[i - 1], s[i]);
    let at = left;
    for (; at < d; at += every) out.push([s[i - 1][0] + ((s[i][0] - s[i - 1][0]) * at) / d, s[i - 1][1] + ((s[i][1] - s[i - 1][1]) * at) / d]);
    left = at - d;
  }
  const last = s[s.length - 1];
  return far(out[out.length - 1], last) > 0.001 ? [...out, last] : out;
}
const goals = (p: Puzzle) => p.strokes.flatMap((s) => along(s, 0.14));
/** How many goals a drawing passes, in their order: so direction and the order of strokes count. */
function passed(p: Puzzle, s: State): number {
  const all = goals(p);
  let k = 0;
  for (const line of s) for (const at of along(line, 0.02)) while (k < all.length && far(at, all[k]) <= p.near) k++;
  return k;
}
/** The share of a drawing that is close to the line. */
function tidy(p: Puzzle, s: State): number {
  const path = p.strokes.flatMap((l) => along(l, 0.05)), mine = s.flatMap((l) => along(l, 0.05));
  return mine.filter((at) => path.some((q) => far(at, q) <= p.near * 1.3)).length / Math.max(1, mine.length);
}
/** Plain JSON has no −0. */
const round = (v: number) => Math.round(v * 100) / 100 + 0;

function View({ p, s, set, finish, live }: ViewProps<Puzzle, State>) {
  const g = useRef<SVGGElement>(null);
  const [line, setLine] = useState<P2[]>([]);
  const all = useMemo(() => goals(p), [p]), pts = p.strokes.flat(), U = 100, pad = 0.3;
  const x0 = Math.min(...pts.map(([x]) => x)) - pad, x1 = Math.max(...pts.map(([x]) => x)) + pad, y0 = -pad, y1 = Math.max(1, ...pts.map(([, y]) => y)) + pad;
  const at = (e: PointerEvent): P2 => { const q = pointIn(g.current!.ownerSVGElement!, e); return [round(q.x / U), round(q.y / U)]; };
  const down = (e: PointerEvent) => {
    if (!live) return;
    e.preventDefault();
    let mine = [at(e)];
    setLine(mine);
    track(e, (m) => { const q = at(m); if (far(q, mine[mine.length - 1]) >= 0.03) setLine((mine = [...mine, q])); }, () => {
      setLine([]);
      const now = [...s, mine];
      if (passed(p, now) === all.length) finish(now);
      else { haptic('LIGHT'); set(now); }
    });
  };
  const k = passed(p, line.length ? [...s, line] : s), path = (l: P2[]) => `M${l.map(([x, y]) => `${x * U} ${y * U}`).join(' L')}`, stroke = { fill: 'none', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' } as const;
  let count = 0;
  return (
    <Split board={
      <Svg w={(x1 - x0) * U} h={(y1 - y0) * U} viewBox={`${x0 * U} ${y0 * U} ${(x1 - x0) * U} ${(y1 - y0) * U}`} label={p.text} onPointerDown={down} style={{ touchAction: 'none' }}>
        <g ref={g}>
          <rect x={x0 * U} y={y0 * U} width={(x1 - x0) * U} height={(y1 - y0) * U} fill="transparent" />
          {p.kind !== 'line' && [0, 0.45, 1].map((y) => <line key={y} x1={x0 * U} x2={x1 * U} y1={y * U} y2={y * U} stroke="var(--line)" stroke-width={1} stroke-dasharray={y === 0.45 ? '4 4' : undefined} />)}
          {p.strokes.map((l, i) => <path key={i} d={path(l)} {...stroke} stroke="#36435a" stroke-width={p.near * U * 1.1} />)}
          {all.map(([x, y], i) => <circle key={i} cx={x * U} cy={y * U} r={2} fill={i < k ? '#8bd17c' : '#8fa3c0'} />)}
          {[...s, line].map((l, i) => l.length > 0 && <path key={i} d={path(l.length > 1 ? l : [l[0], l[0]])} {...stroke} stroke="#ffc857" stroke-width={6} />)}
          {live && p.strokes.map((l, i) => { const start = count; count += along(l, 0.14).length; return k === start ? <circle key={i} cx={l[0][0] * U} cy={l[0][1] * U} r={9} fill="#8bd17c" /> : null; })}
          {live && k < all.length && k > 0 && <circle cx={all[k][0] * U} cy={all[k][1] * U} r={7} fill="none" stroke="#8bd17c" stroke-width={3} />}
        </g>
      </Svg>
    }>
      {live && <Button kind="soft" disabled={!s.length} onTap={() => set([])}>Start again</Button>}
    </Split>
  );
}

const LINES: Record<string, P2[]> = {
  'line down': [[0.5, 0], [0.5, 1]],
  'line across': [[0, 0.5], [1.4, 0.5]],
  slide: [[0, 0], [1, 1]],
  zigzag: [[0, 1], [0.35, 0], [0.7, 1], [1.05, 0], [1.4, 1]],
  wave: Array.from({ length: 25 }, (_, i): P2 => [i * 0.07, 0.5 + 0.35 * Math.sin((i * Math.PI) / 6)]),
  circle: arc(0.5, 0.5, 0.5, 0.5, -90, -450),
  'steep hill': [[0, 1], [1, 0]],
  mountain: [[0, 1], [0.6, 0], [1.2, 1]],
  valley: [[0, 0], [0.6, 1], [1.2, 0]],
  triangle: [[0.5, 0], [1, 1], [0, 1], [0.5, 0]],
  square: [[0, 0], [0, 1], [1, 1], [1, 0], [0, 0]],
  diamond: [[0.5, 0], [0, 0.5], [0.5, 1], [1, 0.5], [0.5, 0]],
  rectangle: [[0, 0.15], [0, 0.85], [1.4, 0.85], [1.4, 0.15], [0, 0.15]],
  stairs: [[0, 1], [0, 0.66], [0.45, 0.66], [0.45, 0.33], [0.9, 0.33], [0.9, 0], [1.35, 0]],
  rainbow: arc(0.7, 0.9, 0.7, 0.8, -180, 0),
  'big smile': arc(0.7, 0.1, 0.7, 0.8, 180, 0),
  egg: arc(0.5, 0.5, 0.38, 0.5, -90, -450),
  river: Array.from({ length: 25 }, (_, i): P2 => [0.5 + 0.3 * Math.sin((i * Math.PI) / 6), i / 24]),
  snail: Array.from({ length: 41 }, (_, i): P2 => { const t = (i * Math.PI) / 10, far = 0.1 + i * 0.01; return [0.5 + far * Math.cos(t), 0.5 + far * Math.sin(t)]; }),
  arrow: [[0, 0.5], [1.2, 0.5], [0.8, 0.15], [1.2, 0.5], [0.8, 0.85]],
};
const ALPHABET = 'abcdefghijklmnopqrstuvwxyz';

function make(r: Rng, n: number, grade: GradeKey): Puzzle {
  if (n <= 0) {
    const text = r.deal(n < 0 ? [...Object.keys(LINES), ...ALPHABET.toUpperCase()] : [...ALPHABET.toUpperCase(), ...ALPHABET, ...'0123456789']);
    return { text, kind: LINES[text] ? 'line' : /\d/.test(text) ? 'number' : 'letter', cursive: false, strokes: LINES[text] ? [LINES[text]] : write(text, false), near: n < 0 ? 0.2 : 0.17 };
  }
  const word = (g: GradeKey, max: number) => r.deal([...words.grades[g], ...words.grades.SK, ...words.grades.JK].filter((w) => w.length <= max && /^[a-z]{2,}$/.test(w)));
  const text = n <= 2 && r.deal([true, false]) ? r.deal([...ALPHABET]) : n <= 3 ? word(grade, n <= 2 ? 3 : 4) : n <= 5 ? word(grade, 6) : `${word(grade, 5)} ${word('G3', 4)}`;
  const cursive = n >= 2;
  return { text, kind: text.length === 1 ? 'letter' : 'word', cursive, strokes: write(text, cursive), near: n <= 2 ? 0.15 : 0.14 };
}

/** Trace a line, a letter, a number or a word with a finger, in the order it is written. */
export default game<Puzzle, State>({
  make: (r, g) => make(r, g.n, g.key),
  begin: () => [],
  check: (p, s) => passed(p, s) === goals(p).length && tidy(p, s) >= 0.7,
  solve: (p) => p.strokes.map((s) => s.map(([x, y]): P2 => [round(x), round(y)])),
  prompt: (p) => (p.kind === 'line' ? `Trace the ${p.text}` : `Trace the ${p.kind}${p.text.includes(' ') ? 's' : ''} ${p.text}${p.cursive ? ' in cursive' : ''}`),
  answer: (p) => p.text,
  given: (p, s) => `${Math.round((passed(p, s) / goals(p).length) * 100)}% traced, ${Math.round(tidy(p, s) * 100)}% on the line`,
  tries: 2,
  help: () => 'Start at the green dot and follow the line',
  hint: () => 'Stay closer to the line. Once more.',
  again: () => [],
  View,
});
