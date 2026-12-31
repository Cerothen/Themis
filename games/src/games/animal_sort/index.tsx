import { useRef, useState } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import { haptic } from '../../kit/host';
import type { Rng } from '../../kit/rng';
import { Button, cx, pointIn, Svg, track, useWide } from '../../kit/ui';

/** Tubes with animals from the bottom up; an animal is its number in `kinds`. */
interface Puzzle { kinds: string[]; high: number; start: number[][]; solution: [from: number, to: number][] }
interface State { tubes: number[][]; moves: number }

const ANIMALS: Record<string, { face: string; color: string }> = {
  frogs: { face: '🐸', color: '#2f9e55' }, pigs: { face: '🐷', color: '#ffb3cf' }, chicks: { face: '🐤', color: '#ffe14d' }, whales: { face: '🐳', color: '#3aa0f0' }, foxes: { face: '🦊', color: '#ff8a3c' },
  octopuses: { face: '🐙', color: '#a864e8' }, pandas: { face: '🐼', color: '#e9eef5' }, monkeys: { face: '🐵', color: '#a06a42' }, ladybugs: { face: '🐞', color: '#e04a4a' }, koalas: { face: '🐨', color: '#8c9bb0' },
};

/** By grade from JK: kinds of animal, places in a tube, empty tubes, and out of how many mixes the trickiest is taken. */
const LEVELS: [kinds: number, high: number, empty: number, of: number][] = [
  [3, 3, 2, 1], [3, 4, 2, 1], [4, 3, 2, 1], [4, 4, 2, 1], [4, 4, 2, 4], [5, 4, 2, 2], [5, 4, 2, 6], [6, 4, 2, 3], [6, 4, 2, 8], [7, 4, 2, 6],
];

const top = (t: number[]) => t[t.length - 1];
/** How many of one kind are on top. */
const run = (t: number[]) => { let n = 0; while (n < t.length && t[t.length - 1 - n] === top(t)) n++; return n; };
const whole = (t: number[], high: number) => t.length === high && run(t) === high;
const sorted = (tubes: number[][], high: number) => tubes.every((t) => !t.length || whole(t, high));
const fits = (tubes: number[][], high: number, from: number, to: number) => from !== to && tubes[from].length > 0 && tubes[to].length < high && (!tubes[to].length || top(tubes[to]) === top(tubes[from]));
/** Moves all of the kind on top, as many as there is room for. */
function move(tubes: number[][], high: number, from: number, to: number): number[][] {
  const n = Math.min(run(tubes[from]), high - tubes[to].length), who = top(tubes[from]);
  return tubes.map((t, i) => (i === from ? t.slice(0, t.length - n) : i === to ? [...t, ...Array<number>(n).fill(who)] : t));
}
/** Moves that change something: not a whole tube, nor all there is into an empty one. */
function moves(tubes: number[][], high: number): [number, number][] {
  const empty = tubes.findIndex((t) => !t.length), list: [number, number][] = [];
  tubes.forEach((t, from) => { if (t.length && !whole(t, high)) tubes.forEach((o, to) => { if (fits(tubes, high, from, to) && (o.length || (to === empty && run(t) < t.length))) list.push([from, to]); }); });
  return list;
}

/** A way to sort the tubes, or null; gives up after so many steps, which is the same on every device. */
function solve(start: number[][], high: number): [number, number][] | null {
  const seen = new Set<string>(), way: [number, number][] = [];
  let steps = 0;
  const go = (tubes: number[][]): boolean => {
    if (sorted(tubes, high)) return true;
    const key = tubes.map((t) => t.join('')).sort().join();
    if (seen.has(key) || ++steps > 3000) return false;
    seen.add(key);
    // Onto others of its kind first, into an empty tube last.
    for (const [from, to] of moves(tubes, high).sort((a, b) => Number(!tubes[a[1]].length) - Number(!tubes[b[1]].length))) {
      way.push([from, to]);
      if (go(move(tubes, high, from, to))) return true;
      way.pop();
    }
    return false;
  };
  return go(start) ? way : null;
}

/** How often out of 40 somebody who moves without a plan gets stuck. */
function traps(r: Rng, start: number[][], high: number): number {
  let stuck = 0;
  for (let i = 0; i < 40; i++) {
    let tubes = start;
    for (let k = 0; k < 60 && !sorted(tubes, high); k++) { const list = moves(tubes, high); if (!list.length) { stuck++; break; } tubes = move(tubes, high, ...r.pick(list)); }
  }
  return stuck;
}

function make(r: Rng, n: number): Puzzle {
  const [count, high, empty, of] = LEVELS[n + 1], kinds = r.shuffle(Object.keys(ANIMALS)).slice(0, count);
  let best: Puzzle | null = null, most = -1;
  for (let made = 0; made < of; ) {
    const all = r.shuffle(kinds.flatMap((_, k) => Array<number>(high).fill(k))), tubes = kinds.map((_, i) => all.slice(i * high, (i + 1) * high));
    if (tubes.some((t) => run(t) >= high - 1)) continue;
    const start = [...tubes, ...Array.from({ length: empty }, (): number[] => [])], solution = solve(start, high);
    if (!solution) continue;
    made++;
    const score = of > 1 ? traps(r, start, high) : 0;
    if (score > most) { most = score; best = { kinds, high, start, solution }; }
  }
  return best!;
}

const R = 24, STEP = 50, WIDE = 62;
function View({ p, s, set, finish, live }: ViewProps<Puzzle, State>) {
  const past = useRef<State[]>([]), board = useRef<SVGGElement>(null), n = s.tubes.length;
  const wide = useWide();
  const [chosen, setChosen] = useState<number | null>(null), [held, setHeld] = useState<{ from: number; dx: number; dy: number } | null>(null);
  const [no, setNo] = useState<number | null>(null);
  // Two rows on a tall screen.
  const cols = wide || n < 5 ? n : Math.ceil(n / 2), rows = Math.ceil(n / cols), tall = p.high * STEP + 14, row = tall + 34, w = cols * (WIDE + 14), h = rows * row + 6;
  const corner = (i: number) => { const line = Math.floor(i / cols), here = line === rows - 1 ? n - line * cols : cols; return [(w - here * (WIDE + 14)) / 2 + (i % cols) * (WIDE + 14) + 7, line * row + 32]; };
  const stuck = live && !sorted(s.tubes, p.high) && !moves(s.tubes, p.high).length;
  const go = (from: number, to: number) => {
    setChosen(null);
    if (from === to) return;
    if (!fits(s.tubes, p.high, from, to)) { haptic('ERROR'); setNo(to); setTimeout(() => setNo(null), 450); return; }
    haptic('LIGHT');
    past.current.push(s);
    const now = { tubes: move(s.tubes, p.high, from, to), moves: s.moves + 1 };
    if (sorted(now.tubes, p.high)) finish(now); else set(now);
  };
  const tubeAt = (x: number, y: number) => { for (let i = 0; i < n; i++) { const [x0, y0] = corner(i); if (x > x0 - 7 && x < x0 + WIDE + 7 && y > y0 - 34 && y < y0 + tall + 2) return i; } return null; };
  const down = (i: number) => (e: PointerEvent) => {
    if (!live || held) return;
    e.preventDefault();
    const svg = board.current!.ownerSVGElement!, from = pointIn(svg, e), can = s.tubes[i].length > 0;
    let far = false;
    track(e, (m) => {
      const q = pointIn(svg, m);
      far ||= Math.hypot(q.x - from.x, q.y - from.y) > 12;
      if (far && can) { setChosen(null); setHeld({ from: i, dx: q.x - from.x, dy: q.y - from.y }); }
    }, (m, cancelled) => {
      setHeld(null);
      if (cancelled) return;
      if (far) { const q = pointIn(svg, m), to = tubeAt(q.x, q.y); if (can && to !== null) go(i, to); return; }
      if (chosen !== null) go(chosen, i); else if (can) { haptic('LIGHT'); setChosen(i); }
    });
  };
  const restart = () => { past.current = []; setChosen(null); set({ tubes: p.start, moves: 0 }); };
  const order = s.tubes.map((_, i) => i).sort((a, b) => Number(held?.from === a) - Number(held?.from === b));
  return (
    <>
      <Svg w={w} h={h} label={`${n} tubes with animals`} style={{ touchAction: 'none' }}>
        <g ref={board}>
          {order.map((i) => {
            const t = s.tubes[i], [x, y] = corner(i), lifted = chosen === i || held?.from === i ? run(t) : 0, full = whole(t, p.high);
            const from = chosen ?? held?.from ?? null, open = from !== null && from !== i && fits(s.tubes, p.high, from, i);
            return (
              <g key={i} transform={`translate(${x} ${y})`} role="button" aria-label={`Tube ${i + 1}: ${t.length ? t.map((k) => p.kinds[k]).reverse().join(', ') : 'empty'}`} onPointerDown={down(i)} style={{ cursor: 'pointer' }}>
                <rect x={-7} y={-34} width={WIDE + 14} height={tall + 36} fill="transparent" />
                <path d={`M0 0 V${tall - 28} a${WIDE / 2} 28 0 0 0 ${WIDE} 0 V0`} fill="rgba(255,255,255,.1)" stroke={no === i ? '#ff8a80' : full ? '#8bd17c' : open ? '#ffc857' : '#9fc4c0'} stroke-width={open || full || no === i ? 5 : 3} stroke-linecap="round" />
                {t.map((k, at) => {
                  const up = at >= t.length - lifted, { face, color } = ANIMALS[p.kinds[k]], drag = held?.from === i && up ? held : null;
                  const bx = WIDE / 2 + (drag?.dx ?? 0), by = tall - 8 - R - at * STEP + (drag ? drag.dy : up ? -16 : 0);
                  return (
                    <g key={at} class={cx('glide', drag && 'held')} style={{ transform: `translate(${bx}px, ${by}px)` }}>
                      <g class="pop"><circle r={R} fill={color} stroke="#1b2333" stroke-width={2} /><text y={2} text-anchor="middle" dominant-baseline="central" font-size={33}>{face}</text></g>
                    </g>
                  );
                })}
              </g>
            );
          })}
        </g>
      </Svg>
      <div class="row below">
        <Button kind="soft" disabled={!live || !past.current.length} onTap={() => { setChosen(null); set(past.current.pop()!); }}>Undo</Button>
        <p class="count" role="status">{stuck ? 'No move is left. Undo some.' : `${s.moves} ${s.moves === 1 ? 'move' : 'moves'}`}</p>
        <Button kind="soft" disabled={!live || !past.current.length} onTap={restart}>Start again</Button>
      </div>
    </>
  );
}

/** Sort mixed tubes of animals until each kind has a tube of its own. */
export default game<Puzzle, State>({
  make: (r, g) => make(r, g.n),
  begin: (p) => ({ tubes: p.start, moves: 0 }),
  check: (p, s) => sorted(s.tubes, p.high),
  solve: (p) => ({ tubes: p.solution.reduce((t, [from, to]) => move(t, p.high, from, to), p.start), moves: p.solution.length }),
  prompt: () => 'Give each kind of animal a tube of its own',
  answer: (p) => `${p.kinds.slice(0, -1).join(', ')} and ${p.kinds[p.kinds.length - 1]}, each in one tube`,
  given: (p, s) => `${s.tubes.filter((t) => whole(t, p.high)).length} of ${p.kinds.length} kinds sorted in ${s.moves} ${s.moves === 1 ? 'move' : 'moves'}`,
  help: () => 'Animals go into an empty tube, or on top of their own kind.',
  View,
});
