import { useEffect, useRef, useState } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import { haptic } from '../../kit/host';
import type { Rng } from '../../kit/rng';
import { COLORS, pointIn, Svg, track } from '../../kit/ui';

type Point = [x: number, y: number];
/** A piece with a number of quarter turns, the corner of its box at x, y. */
interface Placed { turns: number; x: number; y: number }
interface Puzzle { pieces: number[]; solution: Placed[]; w: number; h: number; hints: boolean }
/** Each piece where it is on the board, or beside it. */
type State = (Placed & { on: boolean })[];

/** The classic set, cut from a square of 4 × 4: large, medium and small triangle, square, parallelogram. */
const SHAPES: Point[][] = [[[0, 0], [4, 0], [2, 2]], [[2, 0], [2, 2], [0, 2]], [[1, 0], [1, 2], [0, 1]], [[0, 1], [1, 0], [2, 1], [1, 2]], [[0, 1], [1, 0], [3, 0], [2, 1]]];
const NAMES = ['large triangle', 'medium triangle', 'small triangle', 'square', 'parallelogram'];
const [LARGE, MEDIUM, SMALL, SQUARE, SLANTED] = [0, 1, 2, 3, 4];

function corners(piece: number, { turns, x, y }: Placed): Point[] {
  let pts = SHAPES[piece];
  for (let i = 0; i < turns % 4; i++) {
    const t = pts.map(([a, b]): Point => [-b, a]), mx = Math.min(...t.map(([a]) => a)), my = Math.min(...t.map(([, b]) => b));
    pts = t.map(([a, b]) => [a - mx, b - my]);
  }
  return pts.map(([a, b]) => [a + x, b + y]);
}
const box = (pts: Point[]) => { const xs = pts.map(([x]) => x), ys = pts.map(([, y]) => y); return [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)]; };
function inside(c: Point[], px: number, py: number): boolean {
  const sides = c.map(([ax, ay], i) => { const [bx, by] = c[(i + 1) % c.length]; return Math.sign((bx - ax) * (py - ay) - (by - ay) * (px - ax)); }).filter((v) => v);
  return sides.every((v) => v === sides[0]);
}
const MIDDLES: Point[] = [[0.5, 0.2], [0.8, 0.5], [0.5, 0.8], [0.2, 0.5]];
/** A quarter of a unit square, cut along its diagonals, as one number. */
const quarter = (x: number, y: number, q: number) => ((y + 32) * 64 + x + 32) * 4 + q;
const BASE = SHAPES.map((_, piece) => [0, 1, 2, 3].map((turns) => {
  const c = corners(piece, { turns, x: 0, y: 0 }), [, , x1, y1] = box(c), out: number[] = [];
  for (let x = 0; x < x1; x++) for (let y = 0; y < y1; y++) MIDDLES.forEach(([a, b], q) => { if (inside(c, x + a, y + b)) out.push(quarter(x, y, q)); });
  return out;
}));
/** The quarters a piece covers: every edge runs along them, so this is exact. */
const covers = (piece: number, { turns, x, y }: Placed) => BASE[piece][turns].map((t) => t + (y * 64 + x) * 4);
/** The quarters that share an edge with one. */
const beside = (t: number) => { const q = t % 4, c = t - q; return [c + [-254, 7, 256, -3][q], c + ((q + 1) % 4), c + ((q + 3) % 4)]; };

function solved(p: Puzzle, s: State): boolean {
  if (s.some((v) => !v.on)) return false;
  const want = new Set(p.pieces.flatMap((k, i) => covers(k, p.solution[i]))), have = p.pieces.flatMap((k, i) => covers(k, s[i]));
  return have.length === want.size && new Set(have).size === want.size && have.every((t) => want.has(t));
}

/** Where each piece waits: squares big enough for any turn, in rows. */
function shelf(pieces: number[], width: number) {
  const size = pieces.map((k) => [4, 2, 2, 2, 3][k]);
  let x = 0, y = 0, row = 0;
  const places = new Map<number, [number, number, number]>();
  for (const i of [...pieces.keys()].sort((a, b) => size[b] - size[a])) {
    if (x + size[i] > width) { x = 0; y += row + 0.4; row = 0; }
    places.set(i, [x, y, size[i]]);
    row = Math.max(row, size[i]); x += size[i] + 0.4;
  }
  return { places, h: y + row };
}

function View({ p, s, set, finish, live }: ViewProps<Puzzle, State>) {
  const g = useRef<SVGGElement>(null);
  const [held, setHeld] = useState<{ i: number; dx: number; dy: number } | null>(null);
  const [wide, setWide] = useState(() => innerWidth > innerHeight * 1.15);
  useEffect(() => { const on = () => setWide(innerWidth > innerHeight * 1.15); addEventListener('resize', on); return () => removeEventListener('resize', on); }, []);
  const W = 12.2, { places, h } = shelf(p.pieces, wide ? 8.8 : W), sw = wide ? 8.8 : W, u = 40;
  // The board, and beside or below it the shelf.
  const vw = wide ? p.w + 1 + sw : Math.max(p.w, W), vh = wide ? Math.max(p.h, h) : p.h + 0.8 + h, bx = wide ? 0 : (vw - p.w) / 2, by = wide ? (vh - p.h) / 2 : 0, sx = wide ? p.w + 1 : 0, sy = wide ? (vh - h) / 2 : p.h + 0.8;
  const spot = (i: number): Placed => {
    if (s[i].on) return { ...s[i], x: s[i].x + bx, y: s[i].y + by };
    const [x, y, size] = places.get(i)!, [, , w0, h0] = box(corners(p.pieces[i], { ...s[i], x: 0, y: 0 }));
    return { ...s[i], x: sx + x + (size - w0) / 2, y: sy + y + (size - h0) / 2 };
  };
  const change = (i: number, v: State[number]) => { const now = s.map((old, k) => (k === i ? v : old)); haptic('LIGHT'); if (solved(p, now)) finish(now); else set(now); };
  const down = (i: number) => (e: PointerEvent) => {
    if (!live || held) return;
    e.preventDefault();
    const svg = g.current!.ownerSVGElement!, from = pointIn(svg, e), at = spot(i), move = (m: PointerEvent) => { const q = pointIn(svg, m); return { i, dx: (q.x - from.x) / u, dy: (q.y - from.y) / u }; };
    setHeld({ i, dx: 0, dy: 0 });
    track(e, (m) => setHeld(move(m)), (m, cancelled) => {
      setHeld(null);
      if (cancelled) return;
      const { dx, dy } = move(m), [, , w0, h0] = box(corners(p.pieces[i], { ...s[i], x: 0, y: 0 }));
      if (Math.hypot(dx, dy) < 0.35) {
        // A tap turns the piece around its middle.
        const turns = (s[i].turns + 1) % 4, [, , w1, h1] = box(corners(p.pieces[i], { turns, x: 0, y: 0 }));
        return change(i, { ...s[i], turns, x: s[i].on ? s[i].x + Math.trunc((w0 - w1) / 2) : 0, y: s[i].on ? s[i].y + Math.trunc((h0 - h1) / 2) : 0 });
      }
      const x = at.x + dx - bx, y = at.y + dy - by, mx = x + w0 / 2, my = y + h0 / 2;
      const on = mx > -0.5 && my > -0.5 && mx < p.w + 0.5 && my < p.h + 0.5;
      change(i, on ? { turns: s[i].turns, x: Math.round(x), y: Math.round(y), on } : { turns: s[i].turns, x: 0, y: 0, on });
    });
  };
  const draw = (pts: Point[]) => pts.map(([x, y]) => `${x * u},${y * u}`).join(' ');
  const order = [...p.pieces.keys()].sort((a, b) => Number(held?.i === a) - Number(held?.i === b));
  return (
    <Svg w={vw * u + 8} h={vh * u + 8} viewBox={`-4 -4 ${vw * u + 8} ${vh * u + 8}`} label="A shape and the pieces to fill it with" style={{ touchAction: 'none' }}>
      <g ref={g}>
        {p.pieces.map((k, i) => <polygon key={i} points={draw(corners(k, { ...p.solution[i], x: p.solution[i].x + bx, y: p.solution[i].y + by }))} fill="#2f736c" stroke={p.hints ? '#8fa3c0' : '#2f736c'} stroke-width={p.hints ? 2 : 1} />)}
        {order.map((i) => {
          const at = spot(i), d = held?.i === i ? held : { dx: 0, dy: 0 };
          return <polygon key={`p${i}`} role="button" aria-label={NAMES[p.pieces[i]]} points={draw(corners(p.pieces[i], { ...at, x: at.x + d.dx, y: at.y + d.dy }))} fill={COLORS[p.pieces[i]]} fill-opacity={0.88} stroke="#1b2333" stroke-width={2} stroke-linejoin="round" onPointerDown={down(i)} style={{ cursor: 'grab' }} />;
        })}
      </g>
    </Svg>
  );
}

/** Two, three, four and five of the seven pieces, for the grades to 4. */
const SETS = [
  [[LARGE, LARGE], [LARGE, MEDIUM], [LARGE, SQUARE], [LARGE, SLANTED], [MEDIUM, SQUARE], [MEDIUM, SLANTED], [LARGE, SMALL], [MEDIUM, SMALL]],
  [[LARGE, LARGE, MEDIUM], [LARGE, LARGE, SQUARE], [LARGE, LARGE, SLANTED], [LARGE, MEDIUM, SQUARE], [LARGE, MEDIUM, SMALL], [LARGE, SQUARE, SMALL], [MEDIUM, SMALL, SMALL], [LARGE, SLANTED, SMALL]],
  [[LARGE, SQUARE, SMALL, SMALL], [LARGE, LARGE, MEDIUM, SQUARE], [LARGE, LARGE, SMALL, SMALL], [LARGE, MEDIUM, SMALL, SMALL], [LARGE, SLANTED, SMALL, SMALL], [LARGE, LARGE, SQUARE, SLANTED], [LARGE, MEDIUM, SQUARE, SLANTED]],
  [[LARGE, LARGE, MEDIUM, SQUARE, SLANTED], [LARGE, LARGE, MEDIUM, SMALL, SMALL], [LARGE, LARGE, SQUARE, SMALL, SMALL], [LARGE, LARGE, SLANTED, SMALL, SMALL], [LARGE, MEDIUM, SQUARE, SMALL, SMALL], [LARGE, MEDIUM, SLANTED, SMALL, SMALL], [LARGE, SQUARE, SLANTED, SMALL, SMALL]],
];

function make(r: Rng, n: number): Puzzle | null {
  const pieces = n <= 4 ? r.deal(SETS[n < 0 ? 0 : n === 0 ? 1 : n <= 2 ? 2 : 3]) : [LARGE, LARGE, MEDIUM, SMALL, SMALL, SQUARE, SLANTED];
  const out: Placed[] = [], covered = new Set<number>();
  for (const piece of pieces) {
    let best: Placed | null = out.length ? null : { turns: r.int(0, 3), x: 0, y: 0 }, least = Infinity;
    for (let i = 0; out.length && i < 250; i++) {
      const at = { turns: r.int(0, 3), x: r.int(-4, 7), y: r.int(-4, 7) }, mine = covers(piece, at);
      // Next to the others along a whole edge, and not over them.
      if (mine.some((t) => covered.has(t)) || mine.reduce((k, t) => k + beside(t).filter((b) => covered.has(b)).length, 0) < 2) continue;
      const [x0, y0, x1, y1] = box([...out, at].flatMap((v, k) => corners(pieces[k], v))), score = (x1 - x0) * (y1 - y0) * 4 + r.int(0, 5);
      if (score < least) { least = score; best = at; }
    }
    if (!best) return null;
    out.push(best);
    covers(piece, best).forEach((t) => covered.add(t));
  }
  const [x0, y0, x1, y1] = box(out.flatMap((v, i) => corners(pieces[i], v)));
  return { pieces, solution: out.map((v) => ({ ...v, x: v.x - x0, y: v.y - y0 })), w: x1 - x0, h: y1 - y0, hints: n <= 2 };
}

/** Fill a shape with the pieces of a tangram. */
export default game<Puzzle, State>({
  make: (r, g) => r.until(() => make(r, g.n), (p) => p !== null)!,
  begin: (p) => p.pieces.map(() => ({ turns: 0, x: 0, y: 0, on: false })),
  check: solved,
  solve: (p) => p.solution.map((v) => ({ ...v, on: true })),
  prompt: () => 'Fill the shape with all the pieces',
  answer: (p) => `all ${p.pieces.length} pieces, without gaps or overlaps`,
  given(p, s) {
    const want = new Set(p.pieces.flatMap((k, i) => covers(k, p.solution[i]))), have = new Set(p.pieces.flatMap((k, i) => (s[i].on ? covers(k, s[i]) : [])));
    return `${Math.round(([...want].filter((t) => have.has(t)).length / want.size) * 100)}% of the shape filled`;
  },
  help: () => 'Drag the pieces, tap one to turn it',
  View,
});
