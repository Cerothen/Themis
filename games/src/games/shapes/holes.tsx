import { game, type ViewProps } from '../../kit/game';
import { type Placed, Tiles } from '../../kit/tiles';
import { COLORS } from '../../kit/ui';

interface Piece { shape: string; turn: number; color: string }
/** Holes for some shapes, and those shapes in another order and perhaps turned. */
interface Puzzle { holes: string[]; pieces: Piece[] }

const ring = (n: number, turn = 0, inner?: number) => Array.from({ length: inner ? n * 2 : n }, (_, i) => {
  const t = -Math.PI / 2 + turn + (i * 2 * Math.PI) / (inner ? n * 2 : n), r = inner && i % 2 ? inner : 44;
  return `${(50 + Math.cos(t) * r).toFixed(1)} ${(50 + Math.sin(t) * r).toFixed(1)}`;
}).join(' L');
const PATHS: Record<string, string> = {
  circle: 'M50 8 A42 42 0 1 0 50.1 8 Z', square: 'M14 14 H86 V86 H14 Z', triangle: 'M50 10 L92 86 L8 86 Z', star: `M${ring(5, 0, 19)} Z`,
  heart: 'M50 90 C-10 48 12 8 34 10 Q46 12 50 26 Q54 12 66 10 C88 8 110 48 50 90 Z', rectangle: 'M6 28 H94 V72 H6 Z',
  pentagon: `M${ring(5)} Z`, hexagon: `M${ring(6)} Z`, octagon: `M${ring(8, Math.PI / 8)} Z`, diamond: 'M50 6 L80 50 L50 94 L20 50 Z',
};

const Shape = ({ shape, turn = 0, color }: { shape: string; turn?: number; color?: string }) => (
  <svg class="shape" viewBox="0 0 100 100" aria-label={shape}>
    <path d={PATHS[shape]} transform={turn ? `rotate(${turn} 50 50)` : undefined} fill={color ?? '#0b1018'} stroke={color ? '#fff' : '#5a6d8f'} stroke-width={3} stroke-linejoin="round" stroke-dasharray={color ? undefined : '7 5'} />
  </svg>
);

const right = (p: Puzzle, s: Placed, i: number) => s[i] !== null && p.pieces[s[i]!].shape === p.holes[i];

function View({ p, s, set, live }: ViewProps<Puzzle, Placed>) {
  return <Tiles kind="shapes" s={s} set={set} live={live} count={p.pieces.length} good={(i) => right(p, s, i)}
    tile={(i) => { const t = p.pieces[i], home = s.indexOf(i); return <Shape {...t} turn={home >= 0 && p.holes[home] === t.shape ? 0 : t.turn} />; }}
    empty={(i) => <Shape shape={p.holes[i]} />} />;
}

export default game<Puzzle, Placed>({
  make(r, g) {
    const known = Object.keys(PATHS).slice(0, g.n < 0 ? 5 : g.n === 0 ? 7 : 10);
    const holes = r.shuffle(known).slice(0, g.n < 0 ? 3 : 4), colors = r.shuffle(COLORS);
    return { holes, pieces: r.mix(holes).map((shape, i) => ({ shape, color: colors[i], turn: g.n <= 0 ? 0 : r.pick([30, 60, 90, 135, 200]) })) };
  },
  begin: (p) => p.holes.map(() => null),
  check: (p, s) => p.holes.every((_, i) => right(p, s, i)),
  solve: (p) => p.holes.map((h) => p.pieces.findIndex((t) => t.shape === h)),
  prompt: () => 'Put each shape in its hole',
  answer: (p) => p.holes.join(', '),
  given: (p, s) => s.map((t) => (t === null ? '–' : p.pieces[t].shape)).join(', '),
  ready: (_, s) => !s.includes(null),
  tries: 3,
  help: () => 'Drag the shapes',
  hint: () => 'Not every shape fits. Look at the corners.',
  View,
});
