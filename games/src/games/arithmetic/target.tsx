import { game, type ViewProps } from '../../kit/game';
import { num } from '../../kit/quiz';
import type { Rng } from '../../kit/rng';
import { type Placed, Tiles } from '../../kit/tiles';

/** Fill the holes so that the sum comes to the target; ops stand between the holes. */
interface Puzzle { ops: ('+' | '−' | '×')[]; target: number; tiles: number[]; answer: Placed }

/** Multiplication, which only ever comes first, goes before the rest. */
const work = (ops: Puzzle['ops'], v: number[]) => ops.reduce((t, op, i) => (op === '+' ? t + v[i + 1] : op === '−' ? t - v[i + 1] : t * v[i + 1]), v[0]);
const result = (p: Puzzle, s: Placed) => (s.includes(null) ? null : work(p.ops, s.map((t) => p.tiles[t!])));
const written = (p: Puzzle, s: Placed) => s.map((t, i) => `${i ? ` ${p.ops[i - 1]} ` : ''}${t === null ? '_' : num(p.tiles[t])}`).join('');

function View({ p, s, set, live }: ViewProps<Puzzle, Placed>) {
  const made = result(p, s);
  return (
    <Tiles s={s} set={set} live={live} count={p.tiles.length} kind={p.ops.length > 1 ? 'three' : undefined} tile={(i) => <span class="weight">{num(p.tiles[i])}</span>}
      before={(i) => i > 0 && <b class="sign">{p.ops[i - 1]}</b>} good={() => made === p.target}
      after={<b class="sign">= {num(p.target)}</b>} />
  );
}

function draw(r: Rng, n: number): Omit<Puzzle, 'answer'> & { answer: Placed } {
  const ops: Puzzle['ops'] =
    n === 1 ? ['+'] : n === 2 ? [r.pick(['+', '−'] as const)] : n === 3 ? r.pick([['+', '+'], ['+', '−']] as Puzzle['ops'][])
    : n <= 6 ? ['×', r.pick(['+', '−'] as const)] : r.pick([['×', '+', '−'], ['×', '−', '+'], ['×', '×', '−']] as Puzzle['ops'][]);
  const max = [0, 9, 20, 40, 9, 12, 12, 9, 12][n], count = [0, 4, 5, 5, 5, 5, 6, 6, 6][n];
  const tiles = r.shuffle(Array.from({ length: max }, (_, i) => i + 1)).slice(0, count), used = r.shuffle(tiles.map((_, i) => i)).slice(0, ops.length + 1);
  return { ops, tiles, answer: used, target: work(ops, used.map((i) => tiles[i])) };
}

export default game<Puzzle, Placed>({
  make: (r, g) => r.until(() => draw(r, g.n), (p) => p.target > 0),
  begin: (p) => p.answer.map(() => null),
  check: (p, s) => result(p, s) === p.target,
  solve: (p) => p.answer,
  prompt: (p) => `Use the tiles to make ${num(p.target)}`,
  answer: (p) => `${written(p, p.answer)} = ${num(p.target)}`,
  given: (p, s) => `${written(p, s)}${s.includes(null) ? '' : ` = ${num(result(p, s)!)}`}`,
  ready: (_, s) => !s.includes(null),
  tries: 3,
  help: () => 'Drag tiles into the holes. There can be more than one way.',
  hint: (p, s) => `That makes ${num(result(p, s)!)}. Try other tiles.`,
  View,
});
