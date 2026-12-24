import { game, type ViewProps } from '../../kit/game';
import { Points } from '../../kit/points';
import { num } from '../../kit/quiz';
import { Read } from '../../kit/read';
import type { Rng } from '../../kit/rng';
import { Split } from '../../kit/ui';

type Point = [x: number, y: number];
/** Put a bolt at each clue's point. Marks are points with a name to start from. */
interface Puzzle { min: number; max: number; numbers: boolean; marks: [string, Point][]; clues: { text: string; at: Point }[] }

const same = (a: Point, b: Point) => a[0] === b[0] && a[1] === b[1];
const has = (list: Point[], a: Point) => list.some((b) => same(a, b));
const name = ([x, y]: Point) => `(${num(x)}, ${num(y)})`;

function View({ p, s, set, live }: ViewProps<Puzzle, Point[]>) {
  const want = p.clues.map((c) => c.at);
  const tap = (x: number, y: number) => set((old) => has(old, [x, y]) ? old.filter((b) => !same(b, [x, y])) : old.length < p.clues.length ? [...old, [x, y]] : p.clues.length === 1 ? [[x, y]] : old);
  return (
    <Split board={
      <Points min={p.min} max={p.max} numbers={p.numbers} onTap={tap}>
        {(X, Y) => (
          <>
            {p.marks.map(([t, [x, y]]) => <g key={t}><circle cx={X(x)} cy={Y(y)} r={20} fill="#ffc857" /><text x={X(x)} y={Y(y)} text-anchor="middle" dominant-baseline="central" font-size={26} font-weight={700} fill="#1b2333">{t}</text></g>)}
            {s.map(([x, y]) => <g key={`${x}.${y}`}><circle cx={X(x)} cy={Y(y)} r={18} fill={live ? '#8fb8ff' : has(want, [x, y]) ? '#8bd17c' : '#ff8a80'} stroke="#1b2333" stroke-width={3} /><path d={`M${X(x) - 9} ${Y(y)} h18 M${X(x)} ${Y(y) - 9} v18`} stroke="#1b2333" stroke-width={4} /></g>)}
          </>
        )}
      </Points>
    }>
      <ul class="clues">{p.clues.map((c, i) => <li key={i}><Read text={c.text} /></li>)}</ul>
      <p class="count">{s.length} of {p.clues.length} {p.clues.length === 1 ? 'bolt' : 'bolts'}</p>
    </Split>
  );
}

/** Every place for a star on the small board, with every side of it that has a point. */
const BESIDE = ([['above', 0, 1], ['below', 0, -1], ['left of', -1, 0], ['right of', 1, 0]] as [string, number, number][])
  .flatMap(([word, dx, dy]) => Array.from({ length: 25 }, (_, i) => ({ star: [i % 5, Math.floor(i / 5)] as Point, word, dx, dy })))
  .filter(({ star: [x, y], dx, dy }) => Math.min(x + dx, y + dy) >= 0 && Math.max(x + dx, y + dy) <= 4);

function draw(r: Rng, n: number): Puzzle {
  const at = (lo: number, hi: number): Point => [r.int(lo, hi), r.int(lo, hi)];
  if (n <= 0) {
    const { star, word, dx, dy } = r.deal(BESIDE);
    return { min: 0, max: 4, numbers: false, marks: [['★', star]], clues: [{ text: `Put a bolt ${word} the star`, at: [star[0] + dx, star[1] + dy] }] };
  }
  const steps = (dx: number, dy: number) => [dx && `${Math.abs(dx)} ${dx > 0 ? 'right' : 'left'}`, dy && `${Math.abs(dy)} ${dy > 0 ? 'up' : 'down'}`].filter(Boolean).join(' and ');
  if (n <= 3) {
    const star = at(1, 4);
    return { min: 0, max: 6, numbers: false, marks: [['★', star]], clues: Array.from({ length: n === 3 ? 2 : 1 }, () => { const [dx, dy] = r.until(() => at(-3, 3), ([x, y]) => x !== 0 || y !== 0); return { text: `Go ${steps(dx, dy)} from the star`, at: [star[0] + dx, star[1] + dy] as Point }; }) };
  }
  if (n <= 6) {
    const [min, max] = n === 6 ? [-5, 5] : [0, 8];
    return { min, max, numbers: true, marks: [], clues: Array.from({ length: n === 4 ? 2 : 3 }, () => { const p = at(min, max); return { text: `A bolt at ${name(p)}`, at: p }; }) };
  }
  const a = at(-4, 4), b = at(-4, 4), [tx, ty] = r.until(() => at(-3, 3), ([x, y]) => x !== 0 || y !== 0);
  const moves: [string, number, number][] = [['Reflect A in the y-axis', -a[0], a[1]], ['Reflect B in the x-axis', b[0], -b[1]], [`Move A ${steps(tx, ty)}`, a[0] + tx, a[1] + ty]];
  if (n === 8) moves.push(['Rotate B 180° about (0, 0)', -b[0], -b[1]], ['Rotate A 90° clockwise about (0, 0)', a[1], -a[0]]);
  // −0 is 0 on a grid.
  return { min: -5, max: 5, numbers: true, marks: [['A', a], ['B', b]], clues: r.shuffle(moves).slice(0, n === 7 ? 2 : 3).map(([text, x, y]) => ({ text, at: [x + 0, y + 0] })) };
}

/** Bolt the scaffold together at the points the clues describe. */
export default game<Puzzle, Point[]>({
  make: (r, g) => r.until(() => draw(r, g.n), (p) => {
    const at = p.clues.map((c) => c.at), marks = p.marks.map(([, m]) => m);
    return at.every((c, i) => Math.min(...c) >= p.min && Math.max(...c) <= p.max && !has(at.slice(0, i), c) && !has(marks, c)) && !marks.some((m, i) => has(marks.slice(0, i), m));
  }, 2000),
  begin: () => [],
  check: (p, s) => s.length === p.clues.length && p.clues.every((c) => has(s, c.at)),
  solve: (p) => p.clues.map((c) => c.at),
  prompt: (p) => (p.clues.length === 1 ? p.clues[0].text : 'Put a bolt at each point'),
  say: (p) => p.clues.map((c) => c.text),
  answer: (p) => p.clues.map((c) => (p.numbers ? name(c.at) : c.text)).join(', '),
  given(p, s) {
    if (p.numbers) return s.map(name).join(', ') || '–';
    const [x, y] = p.marks[0][1], side = (d: number, more: string, less: string) => (d ? `${Math.abs(d)} ${d > 0 ? more : less}` : '');
    return s.map((b) => [side(b[0] - x, 'right', 'left'), side(b[1] - y, 'up', 'down')].filter(Boolean).join(' and ') || 'on the star').join(', ') || '–';
  },
  ready: (p, s) => s.length === p.clues.length,
  tries: 2,
  help: () => 'Tap a point to put in a bolt, tap it again to take it out',
  hint: (p, s) => { const k = p.clues.filter((c) => has(s, c.at)).length; return p.clues.length === 1 ? 'Not there. One more try.' : `${k} of ${p.clues.length} ${k === 1 ? 'is' : 'are'} right. One more try.`; },
  View,
});
