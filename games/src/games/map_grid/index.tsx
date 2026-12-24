import { game, type ViewProps } from '../../kit/game';
import { Points } from '../../kit/points';
import { num } from '../../kit/quiz';
import type { Rng } from '../../kit/rng';
import { Svg } from '../../kit/ui';

/** Squares named by letter and number, or points by x and y from min on both axes; how, when the place isn't just named. */
interface Puzzle { size: number; min: number | null; target: [number, number]; how?: string }
type State = [number, number] | null;

/** x counts from the left and y from the top for squares, from the bottom for points. */
const label = (p: Puzzle, [x, y]: [number, number]) => (p.min === null ? `${String.fromCharCode(65 + x)}${y + 1}` : `(${num(x)}, ${num(y)})`);

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  const u = 60, n = p.size, w = n * u;
  const pin = (x: number, y: number, right: boolean) => <text x={x} y={y} text-anchor="middle" font-size={44} pointer-events="none" opacity={right ? 1 : 0.45}>📍</text>;
  const axis = { fill: 'var(--dim)', 'font-size': 26, 'text-anchor': 'middle', 'dominant-baseline': 'central' } as const;
  const places = Array.from({ length: n * n }, (_, c): [number, number] => [c % n, Math.floor(c / n)]);
  if (p.min === null) return (
    <Svg w={w + 50} h={w + 50} label="A map with squares">
      {places.map(([x, y]) => <rect key={`${x}.${y}`} class="cell" x={50 + x * u + 2} y={50 + y * u + 2} width={u - 4} height={u - 4} rx={6} fill={(x * 7 + y * 5) % 11 < 3 ? '#2b5a75' : (x + y * 3) % 7 < 3 ? '#3b6b45' : '#4c7d4f'} onClick={() => set([x, y])} />)}
      {Array.from({ length: n }, (_, i) => <g key={i}><text x={50 + i * u + u / 2} y={28} {...axis}>{String.fromCharCode(65 + i)}</text><text x={26} y={50 + i * u + u / 2} {...axis}>{i + 1}</text></g>)}
      {s && pin(50 + s[0] * u + u / 2, 50 + s[1] * u + u / 2 + 10, true)}
      {!live && s && String(s) !== String(p.target) && pin(50 + p.target[0] * u + u / 2, 50 + p.target[1] * u + u / 2 + 10, false)}
    </Svg>
  );
  const min = p.min;
  return (
    <Points min={min} max={min + n - 1} onTap={(x, y) => set([x, y])}>
      {(X, Y) => <>{s && pin(X(s[0]), Y(s[1]), true)}{!live && s && String(s) !== String(p.target) && pin(X(p.target[0]), Y(p.target[1]), false)}</>}
    </Points>
  );
}

/** For JK and SK: every square by its name (twice, so that it comes often enough), and beside another one. */
const NEAR = [4, 5].map((size) => Array.from({ length: size * size }, (_, i): [number, number] => [i % size, Math.floor(i / size)]).flatMap(([x, y]): Puzzle[] => {
  const p: Puzzle = { size, min: null, target: [x, y] };
  const beside = ([['above', 0, 1], ['below', 0, -1], ['left of', 1, 0], ['right of', -1, 0]] as [string, number, number][]).map(([word, dx, dy]) => [word, x + dx, y + dy] as const);
  return [p, p, ...beside.filter(([, a, b]) => Math.min(a, b) >= 0 && Math.max(a, b) < size).map(([word, a, b]) => ({ ...p, how: `Drop the pin on the square ${word} ${label(p, [a, b])}` }))];
}));

function place(r: Rng, n: number): Puzzle {
  if (n <= 0) return r.deal(NEAR[n + 1]);
  if (n <= 3) { const size = n === 1 ? 5 : 6; return { size, min: null, target: r.deal(Array.from({ length: size * size }, (_, i): [number, number] => [i % size, Math.floor(i / size)])) }; }
  const [size, min] = n <= 5 ? [6, 0] : [9, -4], points = Array.from({ length: size * size }, (_, i): [number, number] => [min + (i % size), min + Math.floor(i / size)]);
  // Mostly off the axes, so that both signs matter.
  return { size, min, target: r.deal(points.filter(([x, y]) => min === 0 || (x !== 0 && y !== 0) || (x + y) % 3 === 0)) };
}

/** The place has to be worked out: steps from another place, a mirror or a middle. */
function hidden(r: Rng, p: Puzzle): Puzzle {
  const { size, min, target: [x, y] } = p, low = min ?? 0, high = low + size - 1, at = () => r.int(low, high);
  const [a, b] = r.until((): [number, number] => [at(), at()], ([i, j]) => i !== x && j !== y), right = x - a, up = min === null ? b - y : y - b;
  const hows = [`Start at ${label(p, [a, b])}. Go ${Math.abs(right)} ${right > 0 ? 'right' : 'left'} and ${Math.abs(up)} ${up > 0 ? 'up' : 'down'}. Drop the pin there.`];
  if (min !== null && min < 0) {
    if (x) hows.push(`Mirror ${label(p, [-x, y])} in the y-axis and drop the pin there`);
    if (y) hows.push(`Mirror ${label(p, [x, -y])} in the x-axis and drop the pin there`);
  }
  const [c, d] = [2 * x - a, 2 * y - b];
  if (min !== null && Math.min(c, d) >= low && Math.max(c, d) <= high) hows.push(`Drop the pin halfway between ${label(p, [a, b])} and ${label(p, [c, d])}`);
  return { ...p, how: r.pick(hows) };
}

/** A place that is named or, from grade 1, sometimes one to work out. */
export default game<Puzzle, State>({
  make(r, g) {
    // First the kind, so that each has its own deck of places.
    const work = g.n >= 1 && r.deal(g.n === 1 ? [true, false] : [true, true, false]), p = place(r, g.n);
    return work ? hidden(r, p) : p;
  },
  begin: () => null,
  check: (p, s) => String(s) === String(p.target),
  solve: (p) => p.target,
  prompt: (p) => p.how ?? `Drop the pin on ${label(p, p.target)}`,
  answer: (p) => label(p, p.target),
  given: (p, s) => (s ? label(p, s) : '–'),
  ready: (_, s) => s !== null,
  tries: 2,
  help: (p) => (p.min === null ? 'Tap the square' : 'Tap the point'),
  hint: (p, s) => `That is ${label(p, s!)}. One more try.`,
  calculator: true,
  View,
});
