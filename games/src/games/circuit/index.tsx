import { useEffect } from 'preact/hooks';
import { useRun } from '../../kit/animate';
import { game, type ViewProps } from '../../kit/game';
import type { Rng } from '../../kit/rng';
import { Button, Svg } from '../../kit/ui';

/** Tiles row by row. A tile is the sum of the sides it joins: 1 up, 2 right, 4 down, 8 left. */
interface Puzzle { size: number; solution: number[]; start: number[]; battery: number; bulbs: number[] }

const SIDES = [1, 2, 4, 8];
const turn = (tile: number, times = 1): number => (times ? turn(((tile << 1) | (tile >> 3)) & 15, times - 1) : tile);
function step(cell: number, side: number, size: number): number | null {
  const x = cell % size, y = Math.floor(cell / size);
  return side === 1 ? (y > 0 ? cell - size : null) : side === 4 ? (y < size - 1 ? cell + size : null) : side === 2 ? (x < size - 1 ? cell + 1 : null) : x > 0 ? cell - 1 : null;
}

/** The way the current takes from the battery, and whether it comes back to it. */
function flow(p: Pick<Puzzle, 'size' | 'battery'>, tiles: number[]): { way: number[]; closed: boolean } {
  const way = [p.battery];
  let cell = p.battery, side = SIDES.find((k) => tiles[cell] & k)!;
  for (;;) {
    const next = step(cell, side, p.size), back = turn(side, 2);
    if (next === null || !(tiles[next] & back)) return { way, closed: false };
    if (next === p.battery) return { way, closed: true };
    way.push(next);
    side = tiles[next] & ~back;
    cell = next;
  }
}
const lit = (p: Pick<Puzzle, 'size' | 'battery' | 'bulbs'>, tiles: number[]) => { const { way, closed } = flow(p, tiles); return closed && p.bulbs.every((b) => way.includes(b)); };

function View({ p, s, set, finish, live, prefs }: ViewProps<Puzzle, number[]>) {
  const { at, started, run, reset } = useRun(live, prefs.reducedMotion);
  useEffect(() => { if (live) reset(); }, [s]);
  const { way } = flow(p, s), hot = new Set(way.slice(0, Math.ceil(at))), won = lit(p, s) && at >= way.length, busy = !live || started, u = 100, w = p.size * u;
  const ends: Record<number, string> = { 1: '50 0', 2: '100 50', 4: '50 100', 8: '0 50' };
  return (
    <>
      <Svg w={w} h={w} label="Wire tiles">
        {s.map((tile, c) => {
          const fixed = c === p.battery || p.bulbs.includes(c), color = hot.has(c) ? '#ffc857' : '#b0bec5';
          return (
            <g key={c} transform={`translate(${(c % p.size) * u} ${Math.floor(c / p.size) * u})`} role={tile && !fixed ? 'button' : undefined} aria-label={tile && !fixed ? 'Wire' : undefined} onClick={tile && !fixed && !busy ? () => set((old) => old.map((t, i) => (i === c ? turn(t) : t))) : undefined}>
              <rect x={3} y={3} width={94} height={94} rx={12} fill={fixed ? '#1f5f58' : tile ? '#0b4a44' : '#0a302c'} />
              {tile > 0 && <path d={`M${SIDES.filter((k) => tile & k).map((k) => ends[k]).join(' Q50 50 ')}`} fill="none" stroke={color} stroke-width={14} />}
              {fixed && <><circle cx={50} cy={50} r={33} fill={c !== p.battery && won ? '#ffe27a' : '#1b2333'} stroke={color} stroke-width={4} /><text x={50} y={52} text-anchor="middle" dominant-baseline="central" font-size={38}>{c === p.battery ? '🔋' : '💡'}</text></>}
            </g>
          );
        })}
      </Svg>
      {live && <Button kind="go wide" disabled={busy} onTap={() => run(way.length, 300 + way.length * 70, () => { finish(s); setTimeout(reset, 1200); })}>Switch on</Button>}
    </>
  );
}

/** A loop without crossings: a rectangle whose sides are pushed outward here and there. */
function loop(size: number, bumps: number, r: Rng): number[] {
  const w = r.int(2, size), h = r.int(2, size), x0 = r.int(0, size - w), y0 = r.int(0, size - h), at = (x: number, y: number) => (y0 + y) * size + x0 + x, out: number[] = [];
  for (let x = 0; x < w; x++) out.push(at(x, 0));
  for (let y = 1; y < h; y++) out.push(at(w - 1, y));
  for (let x = w - 2; x >= 0; x--) out.push(at(x, h - 1));
  for (let y = h - 2; y > 0; y--) out.push(at(0, y));
  for (let i = 0; i < bumps * 4 && out.length < size * size - 1; i++) {
    const k = r.int(0, out.length - 1), a = out[k], b = out[(k + 1) % out.length], side = turn(sideTo(a, b, size), r.bool() ? 1 : 3), c = step(a, side, size), d = step(b, side, size);
    if (c !== null && d !== null && !out.includes(c) && !out.includes(d)) out.splice(k + 1, 0, c, d);
  }
  return out;
}
const sideTo = (a: number, b: number, size: number) => SIDES.find((k) => step(a, k, size) === b)!;

function make(r: Rng, n: number): Puzzle {
  const size = n <= 0 ? 3 : n <= 2 ? 4 : n <= 5 ? 5 : 6, count = n >= 6 ? 2 : 1, round = loop(size, size === 3 ? 1 : size * 2, r), len = round.length, from = r.int(0, len - 1), way = [...round.slice(from), ...round.slice(0, from)];
  const solution: number[] = Array(size * size).fill(0);
  way.forEach((c, i) => { solution[c] = sideTo(c, way[(i + len - 1) % len], size) | sideTo(c, way[(i + 1) % len], size); });
  const battery = way[0], bulbs = Array.from({ length: count }, (_, i) => way[Math.floor(((i + 1) * len) / (count + 1))]);
  // From grade 3 there are wires that belong nowhere.
  if (n >= 3) solution.forEach((t, c) => { if (!t && r.int(1, 5) <= 3) solution[c] = turn(r.pick([5, 3]), r.int(0, 3)); });
  const movable = r.shuffle(way.filter((c) => c !== battery && !bulbs.includes(c))).slice(0, n <= 1 ? n + 3 : undefined), start = [...solution];
  for (const c of movable) start[c] = r.until(() => turn(solution[c], r.int(1, 3)), (t) => t !== solution[c]);
  return { size, solution, start, battery, bulbs };
}

/** Turn wire tiles until the current runs from the battery through every bulb and back. */
export default game<Puzzle, number[]>({
  make: (r, g) => r.until(() => make(r, g.n), (p) => !lit(p, p.start)),
  begin: (p) => p.start,
  check: lit,
  solve: (p) => p.solution,
  prompt: (p) => `Turn the wires into one loop from the battery through ${p.bulbs.length > 1 ? 'both bulbs' : 'the bulb'}`,
  answer: (p) => (p.bulbs.length > 1 ? 'a closed loop through both bulbs' : 'a closed loop through the bulb'),
  given: (p, s) => { const { way, closed } = flow(p, s), k = p.bulbs.filter((b) => way.includes(b)).length; return `${closed ? 'a closed loop' : `an open wire of ${way.length} tiles`} through ${k} of ${p.bulbs.length} ${p.bulbs.length > 1 ? 'bulbs' : 'bulb'}`; },
  tries: 3,
  help: () => 'Tap a tile to turn it',
  hint: (p, s) => (flow(p, s).closed ? 'The loop misses a bulb. Try again.' : 'The current stops where the wire is broken. Try again.'),
  View,
});
