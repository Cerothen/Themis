import { useRef, useState } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import { haptic } from '../../kit/host';
import type { Rng } from '../../kit/rng';
import { Button, cx, pointIn, Svg, track } from '../../kit/ui';

/** A vehicle keeps to its lane: a row, or a column when it stands upright. */
interface Vehicle { upright: boolean; lane: number; length: number }
/** The first vehicle is the one to get out, to the right. Places are the first square of each in its lane. */
interface Puzzle { size: number; hero: string; vehicles: Vehicle[]; start: number[]; fewest: number; solution: [vehicle: number, to: number][] }
interface State { at: number[]; moves: number; last: number }

const HEROES: Record<string, { color: string; to: string; icon: string }> = {
  'fire truck': { color: '#e5342e', to: 'the fire', icon: '🔥' }, ambulance: { color: '#ffffff', to: 'the hospital', icon: '🏥' },
  'school bus': { color: '#ffc21a', to: 'school', icon: '🏫' }, 'ice cream truck': { color: '#ff9ccb', to: 'the park', icon: '🎡' }, 'police car': { color: '#2d5bd7', to: 'the station', icon: '🚓' },
};
const PAINTS = ['#5fb7e5', '#8bd17c', '#c3a6ff', '#ff9f5a', '#4fc3b0', '#d9a066', '#9fb0c8', '#e58ab0', '#b9d05a', '#7f8ff0'];

/** By grade from JK: squares a side, vehicles beside the hero, and the fewest moves it takes. */
const LEVELS: [size: number, others: number, least: number, most: number][] = [
  [5, 3, 2, 2], [5, 4, 2, 3], [5, 6, 3, 4], [6, 7, 4, 5], [6, 8, 5, 6], [6, 9, 6, 8], [6, 10, 8, 10], [6, 11, 9, 11], [6, 11, 11, 13], [6, 12, 13, 18],
];

const cells = (v: Vehicle, at: number, size: number) => Array.from({ length: v.length }, (_, i) => (v.upright ? (at + i) * size + v.lane : v.lane * size + at + i));
/** The first and last place a vehicle can slide to. */
function range(p: Pick<Puzzle, 'size' | 'vehicles'>, at: number[], i: number): [number, number] {
  const taken = new Set<number>(), v = p.vehicles[i], free = (k: number) => k >= 0 && k < p.size && !taken.has(v.upright ? k * p.size + v.lane : v.lane * p.size + k);
  p.vehicles.forEach((o, j) => { if (j !== i) for (const c of cells(o, at[j], p.size)) taken.add(c); });
  let from = at[i], to = at[i];
  while (free(from - 1)) from--;
  while (free(to + v.length)) to++;
  return [from, to];
}

/** All places that can be reached from one, or null when there are too many for a slow tablet. */
function reach(p: Pick<Puzzle, 'size' | 'vehicles'>, start: number[], limit: number): { at: number[]; next: number[] }[] | null {
  const { size, vehicles } = p, digit = vehicles.map((_, i) => 6 ** i), first = start.reduce((k, v, i) => k + v * digit[i], 0);
  const index = new Map([[first, 0]]), keys = [first], all = [{ at: start, next: [] as number[] }], taken = new Int8Array(size * size);
  for (let q = 0; q < all.length; q++) {
    const { at, next } = all[q];
    taken.fill(0);
    vehicles.forEach((v, i) => { for (let k = 0; k < v.length; k++) taken[v.upright ? (at[i] + k) * size + v.lane : v.lane * size + at[i] + k] = 1; });
    for (let i = 0; i < vehicles.length; i++) {
      const v = vehicles[i];
      for (const step of [-1, 1]) for (let to = at[i] + step; ; to += step) {
        const edge = step < 0 ? to : to + v.length - 1;
        if (edge < 0 || edge >= size || taken[v.upright ? edge * size + v.lane : v.lane * size + edge]) break;
        const key = keys[q] + (to - at[i]) * digit[i];
        let found = index.get(key);
        if (found === undefined) {
          found = all.length;
          if (found >= limit) return null;
          const moved = at.slice();
          moved[i] = to;
          index.set(key, found); keys.push(key); all.push({ at: moved, next: [] });
        }
        next.push(found);
      }
    }
  }
  return all;
}

/** A crowded road, and out of everything that can be reached from it a place with the right number of moves. */
function draw(r: Rng, n: number, hero: string, ease: number): Puzzle | null {
  const [size, others, least, most] = LEVELS[n + 1], row = Math.floor((size - 1) / 2), vehicles: Vehicle[] = [{ upright: false, lane: row, length: 2 }], start = [r.int(0, 1)];
  const taken = new Set(cells(vehicles[0], start[0], size));
  for (let i = 0; i < 80 && vehicles.length <= others; i++) {
    const v: Vehicle = { upright: r.int(0, 9) < 5, lane: r.int(0, size - 1), length: r.int(0, 9) < 6 ? 2 : 3 }, at = r.int(0, size - v.length), mine = cells(v, at, size);
    // Nobody else drives in the hero's row: they could never get out of the way.
    if ((!v.upright && v.lane === row) || mine.some((c) => taken.has(c))) continue;
    mine.forEach((c) => taken.add(c));
    vehicles.push(v); start.push(at);
  }
  const all = reach({ size, vehicles }, start, 4000);
  if (!all) return null;
  // How far each place is from the nearest one with the hero at the exit.
  const far: number[] = all.map(({ at }) => (at[0] === size - 2 ? 0 : -1)), queue = far.map((d, i) => (d ? -1 : i)).filter((i) => i >= 0);
  for (let q = 0; q < queue.length; q++) for (const i of all[queue[q]].next) if (far[i] < 0) { far[i] = far[queue[q]] + 1; queue.push(i); }
  const top = Math.min(most, far.reduce((x, y) => Math.max(x, y), 0));
  if (top < Math.max(2, least - ease)) return null;
  let at = r.pick(far.map((d, i) => (d === top ? i : -1)).filter((i) => i >= 0));
  const puzzle: Puzzle = { size, hero, vehicles, start: all[at].at, fewest: top, solution: [] };
  while (far[at]) {
    const to = all[at].next.find((i) => far[i] === far[at] - 1)!, moved = all[to].at.findIndex((v, i) => v !== all[at].at[i]);
    puzzle.solution.push([moved, all[to].at[moved]]);
    at = to;
  }
  return puzzle;
}

function make(r: Rng, n: number): Puzzle {
  const hero = r.deal(Object.keys(HEROES));
  // After many roads that are too easy, one that is a little easier will do: a slow tablet must not keep a child waiting.
  for (let i = 0; ; i++) { const p = draw(r, n, hero, Math.floor(i / 20)); if (p) return p; }
}

const out = (p: Puzzle, s: State) => s.at[0] === p.size - 2;
function slide(s: State, i: number, to: number): State {
  if (s.at[i] === to) return s;
  // Going on with the same vehicle is still one move.
  return { at: s.at.map((v, k) => (k === i ? to : v)), moves: s.moves + (s.last === i ? 0 : 1), last: i };
}

/** A vehicle from above, heading right, from 0, 0. */
function Car({ w, color, hero }: { w: number; color: string; hero?: string }) {
  const long = w > 150;
  return (
    <>
      {[18, w - 32].map((x) => <g key={x} fill="#10151f"><rect x={x} y={5} width={16} height={6} rx={2} /><rect x={x} y={49} width={16} height={6} rx={2} /></g>)}
      <rect x={5} y={8} width={w - 10} height={44} rx={hero || long ? 8 : 14} fill={color} stroke="#1b2333" stroke-width={2} />
      <path d={`M${w - 30} 14 h9 q6 16 0 32 h-9 q4 -16 0 -32 Z`} fill="#bfe6ff" stroke="#1b2333" stroke-width={1.5} />
      <path d={`M${w - 8} 14 v6 M${w - 8} 40 v6`} stroke="#fff3b0" stroke-width={4} stroke-linecap="round" />
      {hero === 'fire truck' ? <><path d={`M14 24 H${w - 44} M14 36 H${w - 44} ${[22, 34, 46, 58, 70].map((x) => `M${x} 24 V36`).join(' ')}`} stroke="#f2f4f8" stroke-width={3} /><rect x={w - 42} y={16} width={6} height={28} rx={2} fill="#5c9cff" /></>
        : hero === 'ambulance' ? <><path d="M36 20 h10 v5 h5 v10 h-5 v5 h-10 v-5 h-5 v-10 h5 Z" fill="#e5342e" /><rect x={w - 42} y={16} width={6} height={28} rx={2} fill="#5c9cff" /></>
        : hero === 'school bus' ? <><path d={`M12 18 H${w - 36} M12 42 H${w - 36}`} stroke="#1b2333" stroke-width={2.5} /><rect x={24} y={25} width={20} height={10} rx={2} fill="#fff3b0" stroke="#1b2333" stroke-width={1.5} /><rect x={54} y={25} width={20} height={10} rx={2} fill="#fff3b0" stroke="#1b2333" stroke-width={1.5} /></>
        : hero === 'ice cream truck' ? <><text x={44} y={31} text-anchor="middle" dominant-baseline="central" font-size={30}>🍦</text></>
        : hero === 'police car' ? <><rect x={28} y={9} width={44} height={42} fill="#fff" /><rect x={44} y={14} width={9} height={16} rx={2} fill="#e5342e" /><rect x={44} y={30} width={9} height={16} rx={2} fill="#5c9cff" /></>
        : long ? <path d={`M${w - 46} 9 V51 M22 15 H${w - 56} M22 45 H${w - 56}`} stroke="rgba(27,35,51,.45)" stroke-width={3} />
        : <><rect x={24} y={15} width={w - 60} height={30} rx={8} fill="rgba(255,255,255,.28)" /><path d="M20 16 q-4 14 0 28" fill="none" stroke="#bfe6ff" stroke-width={5} /></>}
    </>
  );
}

const U = 60;
function View({ p, s, set, finish, live }: ViewProps<Puzzle, State>) {
  const past = useRef<State[]>([]), board = useRef<SVGGElement>(null);
  const [held, setHeld] = useState<{ i: number; by: number } | null>(null), [chosen, setChosen] = useState<number | null>(null);
  const w = p.size * U, playing = useRef(live), done = out(p, s), { icon } = HEROES[p.hero];
  const go = (i: number, to: number) => {
    const now = slide(s, i, to);
    if (now === s) return;
    haptic('LIGHT');
    past.current.push(s);
    if (out(p, now)) finish(now); else set(now);
  };
  const back = (to: State) => { setChosen(null); set(to); };
  const down = (i: number) => (e: PointerEvent) => {
    if (!live || held) return;
    e.preventDefault();
    const svg = board.current!.ownerSVGElement!, from = pointIn(svg, e), { upright } = p.vehicles[i], [least, most] = range(p, s.at, i);
    const by = (m: PointerEvent) => { const q = pointIn(svg, m); return Math.min((most - s.at[i]) * U, Math.max((least - s.at[i]) * U, upright ? q.y - from.y : q.x - from.x)); };
    let far = false;
    setHeld({ i, by: 0 });
    track(e, (m) => { const q = pointIn(svg, m); far ||= Math.hypot(q.x - from.x, q.y - from.y) > 12; setHeld({ i, by: by(m) }); }, (m, cancelled) => {
      setHeld(null);
      if (cancelled) return;
      // A tap shows arrows to move it with, for whoever doesn't drag.
      if (!far) return setChosen(chosen === i ? null : i);
      setChosen(null);
      go(i, s.at[i] + Math.round(by(m) / U));
    });
  };
  const place = (i: number, at: number) => { const v = p.vehicles[i]; return v.upright ? [v.lane * U, at * U] : [at * U, v.lane * U]; };
  const row = p.vehicles[0].lane, arrows = live && chosen !== null && !held ? range(p, s.at, chosen) : null;
  return (
    <>
      <Svg w={w + 80} h={w + 20} label={`A crowded road with ${p.vehicles.length} vehicles`} style={{ touchAction: 'none' }}>
        <g ref={board} transform="translate(10 10)">
          <path d={`M-6 -6 H${w + 6} V${row * U} H${w + 70} V${(row + 1) * U} H${w + 6} V${w + 6} H-6 Z`} fill="#5d6777" stroke="#f0c34a" stroke-width={5} stroke-linejoin="round" />
          {Array.from({ length: p.size * p.size }, (_, c) => <rect key={c} x={(c % p.size) * U + 2} y={Math.floor(c / p.size) * U + 2} width={U - 4} height={U - 4} rx={7} fill="#6b7687" />)}
          <path d={`M${w + 6} ${row * U + 30} h14 m-7 -8 l8 8 l-8 8`} stroke="#8bd17c" stroke-width={5} fill="none" stroke-linecap="round" stroke-linejoin="round" />
          <text x={w + 46} y={row * U + 32} text-anchor="middle" dominant-baseline="central" font-size={34}>{icon}</text>
          {p.vehicles.map((v, i) => {
            const [x, y] = place(i, s.at[i]), by = held?.i === i ? held.by : 0, long = v.length * U, gone = i === 0 && done && playing.current;
            return (
              <g key={i} class={cx('glide', held?.i === i && 'held', gone && 'away')} style={{ transform: `translate(${x + (v.upright ? 0 : by) + (gone ? 75 : 0)}px, ${y + (v.upright ? by : 0)}px)`, cursor: 'grab' }} role="button" aria-label={i ? `${v.length > 2 ? 'Truck' : 'Car'} ${i}` : p.hero} onPointerDown={down(i)}>
                <rect width={v.upright ? U : long} height={v.upright ? long : U} fill="transparent" />
                {/* Half of those in columns look up, so that the road looks real. */}
                <g transform={v.upright ? (i % 2 ? `translate(${U} 0) rotate(90)` : `translate(0 ${long}) rotate(-90)`) : i % 2 ? `translate(${long} ${U}) rotate(180)` : undefined}>
                  <Car w={long} color={i ? PAINTS[(i - 1) % PAINTS.length] : HEROES[p.hero].color} hero={i ? undefined : p.hero} />
                </g>
                {chosen === i && <rect x={3} y={6} width={(v.upright ? U : long) - 6} height={(v.upright ? long : U) - 12} rx={12} fill="none" stroke="#ffc857" stroke-width={5} />}
              </g>
            );
          })}
          {arrows && [-1, 1].map((step) => {
            const v = p.vehicles[chosen!], to = s.at[chosen!] + step;
            if (to < arrows[0] || to > arrows[1]) return null;
            const [x, y] = place(chosen!, step < 0 ? to : to + v.length - 1);
            return <g key={step} role="button" aria-label={v.upright ? (step < 0 ? 'Up' : 'Down') : step < 0 ? 'Left' : 'Right'} transform={`translate(${x + 30} ${y + 30}) rotate(${(v.upright ? 90 : 0) + (step < 0 ? 180 : 0)})`} onClick={() => go(chosen!, to)} style={{ cursor: 'pointer' }}><rect x={-30} y={-30} width={60} height={60} fill="transparent" /><circle r={23} fill="#ffc857" stroke="#1b2333" stroke-width={2} /><path d="M-8 -11 L10 0 L-8 11 Z" fill="#1b2333" /></g>;
          })}
        </g>
      </Svg>
      <div class="row below">
        <Button kind="soft" disabled={!live || !past.current.length} onTap={() => back(past.current.pop()!)}>Undo</Button>
        <p class="count">{s.moves} {s.moves === 1 ? 'move' : 'moves'}<br />Best: {p.fewest}</p>
        <Button kind="soft" disabled={!live || !past.current.length} onTap={() => { past.current = []; back({ at: p.start, moves: 0, last: -1 }); }}>Start again</Button>
      </div>
    </>
  );
}

/** Slide the traffic aside until the fire truck can drive out. */
export default game<Puzzle, State>({
  make: (r, g) => make(r, g.n),
  begin: (p) => ({ at: p.start, moves: 0, last: -1 }),
  check(p, s) { const all = p.vehicles.flatMap((v, i) => cells(v, s.at[i], p.size)); return out(p, s) && new Set(all).size === all.length; },
  solve: (p) => p.solution.reduce((s, [i, to]) => slide(s, i, to), { at: p.start, moves: 0, last: -1 } as State),
  prompt: (p) => `Make way! Get the ${p.hero} out to ${HEROES[p.hero].to}`,
  answer: (p) => `the way out, possible in ${p.fewest} moves`,
  given: (p, s) => `${out(p, s) ? 'out' : 'not out yet'} after ${s.moves} ${s.moves === 1 ? 'move' : 'moves'}`,
  help: () => 'Slide the cars forward and back. They cannot turn.',
  View,
});
