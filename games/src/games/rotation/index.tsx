import { game, type ViewProps } from '../../kit/game';
import { groups } from '../../kit/rng';
import { Button, Split, Svg } from '../../kit/ui';

type Op = 'turn' | 'flip' | 'tip';
/** Turn and flip the start pattern into the target, on a grid of size × size cells. */
interface Puzzle { size: number; start: number[]; target: number[]; ops: Op[]; fewest: number }

const NAMES: Record<Op, string> = { turn: 'Turn', flip: 'Flip sideways', tip: 'Flip upside down' };
const ICONS: Record<Op, string> = { turn: '↻', flip: '↔', tip: '↕' };
const apply = (n: number, op: Op, cells: number[]) => cells.map((c) => {
  const x = c % n, y = Math.floor(c / n);
  return { turn: x * n + (n - 1 - y), flip: y * n + (n - 1 - x), tip: (n - 1 - y) * n + x }[op];
}).sort((a, b) => a - b);
const after = (p: Puzzle, moves: Op[]) => moves.reduce((cells, op) => apply(p.size, op, cells), p.start);
const most = (p: Puzzle) => p.fewest + 2;

/** The shortest way from one pattern to another, or null. */
function shortest(n: number, from: number[], to: number[], ops: Op[]): Op[] | null {
  const seen = new Set([String(from)]);
  let edge: [number[], Op[]][] = [[from, []]];
  while (edge.length) {
    const hit = edge.find(([c]) => String(c) === String(to));
    if (hit) return hit[1];
    edge = edge.flatMap(([c, way]) => ops.map((op): [number[], Op[]] => [apply(n, op, c), [...way, op]])).filter(([c]) => !seen.has(String(c)) && !!seen.add(String(c)));
  }
  return null;
}

function Grid({ n, cells, color, label }: { n: number; cells: number[]; color: string; label: string }) {
  return (
    <figure class="grid">
      <Svg w={n * 60} h={n * 60} label={label}>
        {Array.from({ length: n * n }, (_, c) => <rect key={c} class="cell" x={(c % n) * 60 + 3} y={Math.floor(c / n) * 60 + 3} width={54} height={54} rx={8} fill={cells.includes(c) ? color : 'var(--card)'} />)}
      </Svg>
      <figcaption>{label}</figcaption>
    </figure>
  );
}

function View({ p, s, set, live }: ViewProps<Puzzle, Op[]>) {
  const now = after(p, s), open = String(now) === String(p.target);
  return (
    <Split board={<div class="pair"><Grid n={p.size} cells={now} color={open ? '#8bd17c' : '#8fb8ff'} label="Yours" /><Grid n={p.size} cells={p.target} color="#ffc857" label="The lock" /></div>}>
      <div class="row">
        {p.ops.map((op) => <Button key={op} disabled={!live || s.length >= most(p)} label={NAMES[op]} onTap={() => set((old) => [...old, op])}><span class="big">{ICONS[op]}</span><span class="wordy"> {NAMES[op]}</span></Button>)}
        <Button kind="soft" disabled={!live || !s.length} onTap={() => set((old) => old.slice(0, -1))}>Undo</Button>
      </div>
      <p class="count">{s.length} of {most(p)} moves</p>
    </Split>
  );
}

export default game<Puzzle, Op[]>({
  make(r, g) {
    const n = g.n;
    const [size, ops, least, max, few, many]: [number, Op[], number, number, number, number] =
      n <= 1 ? [3, ['flip'], 1, 1, 2, 4] : n <= 3 ? [3, ['turn', 'flip'], 1, 2, 3, 4] : n <= 6 ? [3, ['turn', 'flip', 'tip'], 2, 2, 3, 5] : [4, ['turn', 'flip', 'tip'], 2, 2, 4, 7];
    const all = Array.from({ length: size * size }, (_, c) => c);
    // Every turn and flip must look different, so that there is one way to see it.
    const plain = (start: number[]) => (['turn', 'flip', 'tip'] as Op[]).map((op) => apply(size, op, start)).concat([apply(size, 'turn', apply(size, 'turn', start))]).every((c) => String(c) !== String(start));
    // On the small board each pattern comes once before one comes back.
    const small = size === 3 && r.deal(Array.from({ length: many - few + 1 }, (_, k) => groups(all, few + k)).flat().filter(plain));
    for (;;) {
      const start = small || r.shuffle(all).slice(0, r.int(few, many)).sort((a, b) => a - b);
      if (!small && !plain(start)) continue;
      let target = start;
      for (let i = r.int(least, max + 1); i > 0; i--) target = apply(size, r.pick(ops), target);
      const way = shortest(size, start, target, ops);
      if (way && way.length >= least && way.length <= max) return { size, start, target, ops, fewest: way.length };
    }
  },
  begin: () => [],
  check: (p, s) => s.length <= most(p) && String(after(p, s)) === String(p.target),
  solve: (p) => shortest(p.size, p.start, p.target, p.ops)!,
  prompt: () => 'Turn and flip your pattern to open the lock',
  answer: (p) => shortest(p.size, p.start, p.target, p.ops)!.map((o) => NAMES[o]).join(', '),
  given: (_, s) => s.map((o) => NAMES[o]).join(', ') || '–',
  ready: (_, s) => s.length > 0,
  tries: 2,
  hint: () => 'The patterns are not the same yet. One more try.',
  View,
});
