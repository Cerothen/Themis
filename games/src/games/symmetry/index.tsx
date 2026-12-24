import { game, type ViewProps } from '../../kit/game';
import { groups } from '../../kit/rng';
import { Svg } from '../../kit/ui';

type Line = 'vertical' | 'horizontal' | 'diagonal' | 'both';
/** A grid of size × size squares, numbered row by row. */
interface Puzzle { size: number; line: Line; pattern: number[] }

const xy = (p: Puzzle, c: number) => [c % p.size, Math.floor(c / p.size)];
/** The side of the line the pattern is on. */
function source(p: Puzzle, c: number): boolean {
  const [x, y] = xy(p, c), half = p.size / 2;
  return { vertical: x < half, horizontal: y < half, diagonal: y > x, both: x < half && y < half }[p.line];
}
const editable = (p: Puzzle, c: number) => !source(p, c) && !(p.line === 'diagonal' && c % (p.size + 1) === 0);

function target(p: Puzzle): number[] {
  const n = p.size, at = (x: number, y: number) => y * n + x;
  return p.pattern.flatMap((c) => {
    const [x, y] = xy(p, c), v = at(n - 1 - x, y), h = at(x, n - 1 - y);
    return { vertical: [v], horizontal: [h], diagonal: [at(y, x)], both: [v, h, at(n - 1 - x, n - 1 - y)] }[p.line];
  }).sort((a, b) => a - b);
}

function View({ p, s, set, live }: ViewProps<Puzzle, number[]>) {
  const n = p.size, u = 100, w = n * u, right = target(p), laser = { stroke: '#ff5c7a', 'stroke-width': 10, 'stroke-linecap': 'round' } as const;
  // A little room to fix mistakes, but lighting everything never works.
  const tap = (c: number) => set((old) => (old.includes(c) ? old.filter((k) => k !== c) : old.length < right.length + 3 ? [...old, c].sort((a, b) => a - b) : old));
  return (
    <Svg w={w + 20} h={w + 20} viewBox={`-10 -10 ${w + 20} ${w + 20}`} label={`A grid of ${n} by ${n} with a mirror`}>
      {Array.from({ length: n * n }, (_, c) => {
        const [x, y] = xy(p, c), mine = editable(p, c), on = s.includes(c);
        const fill = p.pattern.includes(c) ? '#ffc857' : on ? (!live && !right.includes(c) ? '#ff8a80' : '#8bd17c') : mine ? '#0b4a44' : '#0a302c';
        return <rect key={c} class="cell" x={x * u + 5} y={y * u + 5} width={u - 10} height={u - 10} rx={12} fill={fill} stroke={mine ? '#2f736c' : 'none'} stroke-width={3} onClick={mine ? () => tap(c) : undefined} />;
      })}
      {(p.line === 'vertical' || p.line === 'both') && <line x1={w / 2} x2={w / 2} y1={0} y2={w} {...laser} />}
      {(p.line === 'horizontal' || p.line === 'both') && <line y1={w / 2} y2={w / 2} x1={0} x2={w} {...laser} />}
      {p.line === 'diagonal' && <line x1={0} y1={0} x2={w} y2={w} {...laser} />}
    </Svg>
  );
}

const names = { vertical: 'the line down the middle', horizontal: 'the line across the middle', diagonal: 'the slanted line', both: 'both lines' };

export default game<Puzzle, number[]>({
  make(r, g) {
    const n = g.n;
    const [size, line, count]: [number, Line, number] =
      n <= 1 ? [4, 'vertical', n === 1 ? 3 : 2]
      : n <= 3 ? [6, r.pick(['vertical', 'horizontal']), r.int(3, 5)]
      : n <= 6 ? [6, r.pick(['vertical', 'horizontal', 'diagonal']), r.int(4, 6)]
      : r.bool() ? [8, 'both', r.int(3, 5)] : [8, 'diagonal', r.int(6, 9)];
    const blank = { size, line, pattern: [] };
    const cells = Array.from({ length: size * size }, (_, c) => c).filter((c) => source(blank, c));
    // Few squares make few patterns: each of them once, before one comes back.
    if (n <= 1) return { size, line, pattern: r.deal((n < 0 ? [2, 3] : [2, 3, 4]).flatMap((k) => groups(cells, k))) };
    return { size, line, pattern: r.shuffle(cells).slice(0, count).sort((a, b) => a - b) };
  },
  begin: () => [],
  check: (p, s) => String(s) === String(target(p)),
  solve: target,
  prompt: (p) => `Mirror the pattern across ${names[p.line]}`,
  answer: (p) => `${p.pattern.length} squares mirrored on a ${p.size} × ${p.size} grid`,
  given: (p, s) => { const t = target(p), ok = s.filter((c) => t.includes(c)).length; return `${ok} of ${t.length} right${s.length > ok ? `, ${s.length - ok} wrong` : ''}`; },
  ready: (_, s) => s.length > 0,
  tries: 2,
  help: () => 'Tap squares to light the mirror image',
  hint: (p, s) => {
    const t = target(p), wrong = s.filter((c) => !t.includes(c)).length, missing = t.filter((c) => !s.includes(c)).length;
    return [wrong && `${wrong} lit by mistake`, missing && `${missing} missing`].filter(Boolean).join(', ') + '. One more try.';
  },
  View,
});
