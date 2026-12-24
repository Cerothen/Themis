import { useEffect } from 'preact/hooks';
import { useRun } from '../../kit/animate';
import { game, type ViewProps } from '../../kit/game';
import { num } from '../../kit/quiz';
import { Button, Split, Stepper, Svg } from '../../kit/ui';

type Point = [x: number, y: number];
/** Metres: x to the right, y up from the ground. */
interface Puzzle {
  launch: Point; hoop: Point;
  /** Half the width of the hoop's opening. */
  half: number;
  angles: number[]; powers: number;
  /** For counting: one step of power flies this far. 0 from grade 3, when power is speed. */
  unit: number;
  wall: Point | null; wind: number; coordinates: boolean;
  solution: State;
}
interface State { angle: number; power: number }
type End = 'scored' | 'short' | 'long' | 'wall' | 'rim';

const G = 9.8, DT = 0.01, RIM = 0.15;

function fly(p: Puzzle, s: State): { trail: Point[]; end: End } {
  const a = (s.angle * Math.PI) / 180, v = p.unit ? Math.sqrt(s.power * p.unit * G) : 4 + s.power;
  let [x, y] = p.launch, vx = v * Math.cos(a), vy = v * Math.sin(a);
  const trail: Point[] = [[x, y]];
  for (let i = 0; i < 4000; i++) {
    const px = x, py = y;
    vx += p.wind * DT; vy -= G * DT; x += vx * DT; y += vy * DT;
    trail.push([x, y]);
    if (p.wall && (px - p.wall[0]) * (x - p.wall[0]) <= 0 && y <= p.wall[1]) return { trail, end: 'wall' };
    if (vy < 0 && py >= p.hoop[1] && y < p.hoop[1]) {
      const off = Math.abs(px + ((x - px) * (py - p.hoop[1])) / (py - y) - p.hoop[0]);
      if (off <= p.half) return { trail, end: 'scored' };
      if (off <= p.half + RIM) return { trail, end: 'rim' };
    }
    if (y <= 0) return { trail, end: x < p.hoop[0] ? 'short' : 'long' };
  }
  return { trail, end: 'long' };
}

interface Level { angles: number[]; powers: number; unit?: number; far: Point; high?: Point; half: number; wind?: number; coordinates?: boolean }
const from = (a: number, b: number, step: number) => Array.from({ length: (b - a) / step + 1 }, (_, i) => a + i * step);
/** By grade, from JK: up to grade 2 the power is the number the ball lands on. */
const LEVELS: Level[] = [
  { angles: [45], powers: 8, unit: 2, far: [1, 8], half: 0.8 },
  { angles: [45], powers: 10, unit: 1, far: [2, 10], half: 0.4 },
  { angles: [45], powers: 10, unit: 1, far: [3, 10], half: 0.4 },
  { angles: [45], powers: 12, unit: 2, far: [2, 12], half: 0.6 },
  { angles: [30, 45, 60], powers: 12, far: [8, 16], high: [1, 2], half: 0.6 },
  { angles: from(20, 70, 10), powers: 14, far: [8, 18], high: [1, 3], half: 0.5 },
  { angles: from(15, 75, 5), powers: 16, far: [10, 20], high: [2, 5], half: 0.45 },
  { angles: from(15, 75, 5), powers: 16, far: [10, 20], high: [1, 5], half: 0.45, wind: 1 },
  { angles: from(10, 80, 5), powers: 18, far: [10, 22], high: [1, 6], half: 0.4, wind: 1.5, coordinates: true },
  { angles: from(10, 80, 5), powers: 20, far: [12, 24], high: [2, 7], half: 0.35, wind: 2, coordinates: true },
];
/** To grade 2: how far, and where the cannon stands, no further than 10 on the line in JK. */
const SPOTS = LEVELS.slice(0, 4).map(({ far: [a, b] }, i) => from(a, b, 1).flatMap((n) => from(0, i < 2 ? 5 : 9, 1).map((at): Point => [n, at])).filter(([n, at]) => i > 0 || n + at <= 10));
const wind = (p: Puzzle) => (p.wind ? `, with wind ${p.wind > 0 ? 'pushing forward' : 'blowing back'}` : '');

function View({ p, s, set, finish, live, prefs }: ViewProps<Puzzle, State>) {
  const { at, started, run, reset } = useRun(live, prefs.reducedMotion);
  useEffect(() => { if (live) reset(); }, [s]);
  const { trail } = fly(p, s), shown = trail.slice(0, Math.max(1, Math.min(trail.length, Math.round(at) + 1)));
  const x0 = p.launch[0] - 1.5, x1 = p.hoop[0] + Math.max(3, (p.hoop[0] - p.launch[0]) * 0.3), u = 600 / (x1 - x0);
  const top = Math.max(p.hoop[1] + 3, (p.wall?.[1] ?? 0) + 2, (x1 - x0) * 0.42), h = top * u + 40;
  const X = (x: number) => (x - x0) * u, Y = (y: number) => (top - y) * u;
  const go = () => { const { trail: t } = fly(p, s); run(t.length, Math.min(2400, t.length * 11), () => { finish(s); setTimeout(reset, 1200); }); };
  const busy = !live || started, [bx, by] = shown[shown.length - 1], size = Math.max(8, Math.min(16, u * 0.35));
  const step = p.unit || (x1 - x0 > 16 ? 5 : 2), ticks = from(Math.ceil(x0 / step), Math.floor(x1 / step), 1).filter((t) => p.coordinates || t >= 0);
  return (
    <Split board={
      <Svg w={600} h={h} label="A cannon and a hoop">
        <rect y={Y(0)} width={600} height={40} fill="#2e6b3a" />
        {ticks.map((t) => <g key={t}><line x1={X(t * step)} x2={X(t * step)} y1={Y(0)} y2={Y(0) + 8} stroke="#fff" stroke-width={2} /><text x={X(t * step)} y={Y(0) + 26} text-anchor="middle" font-size={17} font-weight={700} fill="#fff">{num(p.unit ? t : t * step)}</text></g>)}
        {p.coordinates && <>
          <line x1={X(0)} x2={X(0)} y1={0} y2={Y(0)} stroke="#2f736c" stroke-width={2} />
          {from(2, Math.floor(top), 2).map((y) => <text key={y} x={X(0) - 6} y={Y(y)} text-anchor="end" dominant-baseline="central" font-size={15} fill="var(--dim)">{y}</text>)}
        </>}
        {p.wall && <><rect x={X(p.wall[0]) - 5} y={Y(p.wall[1])} width={10} height={p.wall[1] * u} fill="#8c5a3c" /><text x={X(p.wall[0])} y={Y(p.wall[1]) - 10} text-anchor="middle" font-size={16} fill="var(--dim)">{p.wall[1]} m</text></>}
        {p.hoop[1] > 0 && <line x1={X(p.hoop[0] + p.half)} x2={X(p.hoop[0] + p.half)} y1={Y(p.hoop[1])} y2={Y(0)} stroke="#90a4ae" stroke-width={4} />}
        <path d={`M${X(p.hoop[0] - p.half)} ${Y(p.hoop[1])} L${X(p.hoop[0] - p.half * 0.6)} ${Y(p.hoop[1]) + 22} H${X(p.hoop[0] + p.half * 0.6)} L${X(p.hoop[0] + p.half)} ${Y(p.hoop[1])}`} fill="#ff9f5a55" stroke="#ff9f5a" stroke-width={5} />
        {p.hoop[1] > 0 && !p.coordinates && <text x={X(p.hoop[0])} y={Y(p.hoop[1]) - 14} text-anchor="middle" font-size={16} fill="var(--dim)">{p.hoop[1]} m</text>}
        {p.wind !== 0 && <text x={300} y={28} text-anchor="middle" font-size={22} fill="#8fb8ff">{p.wind > 0 ? 'wind ➜' : '⬅ wind'}</text>}
        <polyline points={shown.filter((_, i) => i % 6 === 0).map(([x, y]) => `${X(x)},${Y(y)}`).join(' ')} fill="none" stroke="#ffc857" stroke-width={3} stroke-dasharray="4 8" />
        <g transform={`translate(${X(p.launch[0])} ${Y(p.launch[1])})`}><rect x={-4} y={-11} width={44} height={22} rx={6} fill="#5a6d8f" transform={`rotate(${-s.angle})`} /><circle r={15} fill="#3a4a66" /></g>
        <circle cx={X(bx)} cy={Y(by)} r={size} fill="#ffc857" stroke="#1b2333" stroke-width={2} />
      </Svg>
    }>
      {p.angles.length > 1 && <Stepper name="Angle" text={`${s.angle}°`} value={p.angles.indexOf(s.angle)} min={0} max={p.angles.length - 1} disabled={busy} onChange={(i) => set({ ...s, angle: p.angles[i] })} />}
      <Stepper name="Power" text={`Power ${s.power}`} value={s.power} min={1} max={p.powers} leap={p.powers > 12 ? 5 : undefined} disabled={busy} onChange={(power) => set({ ...s, power })} />
      {live && <Button kind="go wide" disabled={busy} onTap={go}>Launch</Button>}
    </Split>
  );
}

/** Choose the angle and the power that put the ball into the hoop. */
export default game<Puzzle, State>({
  make(r, g) {
    const lv = LEVELS[g.n + 1], round = (v: number) => Math.round(v * 2) / 2;
    for (;;) {
      const [n, at] = lv.unit ? r.deal(SPOTS[g.n + 1]) : [r.int(...lv.far), 0], from0 = at * (lv.unit ?? 0), hx = lv.unit ? n * lv.unit : n, hy = lv.high ? r.int(...lv.high) : 0;
      const launch: Point = lv.coordinates ? [-r.int(2, 5), r.int(0, 2)] : [from0, 0], hoop: Point = [launch[0] + hx, hy];
      const wall: Point | null = lv.high ? [round(launch[0] + (hx * r.int(35, 65)) / 100), round(hy + r.int(10, 35) / 10)] : null;
      const p: Puzzle = { launch, hoop, half: lv.half, angles: lv.angles, powers: lv.powers, unit: lv.unit ?? 0, wall, wind: lv.wind ? (r.int(-2, 2) * lv.wind) / 2 : 0, coordinates: !!lv.coordinates, solution: { angle: 0, power: 0 } };
      const wins = lv.angles.flatMap((angle) => from(1, lv.powers, 1).map((power) => ({ angle, power }))).filter((s) => fly(p, s).end === 'scored');
      // Possible, and not so easy that most settings work.
      if (wins.length && wins.length <= Math.max(1, (lv.angles.length * lv.powers) / 6)) return { ...p, solution: r.pick(wins) };
    }
  },
  begin(p) {
    const angle = p.angles[p.angles.length >> 1];
    return { angle, power: from(1, p.powers, 1).find((power) => fly(p, { angle, power }).end !== 'scored')! };
  },
  check: (p, s) => fly(p, s).end === 'scored',
  solve: (p) => p.solution,
  prompt: (p) => p.coordinates ? `Launch from (${num(p.launch[0])}, ${p.launch[1]}) into the hoop at (${num(p.hoop[0])}, ${p.hoop[1]})${wind(p)}`
    : p.unit ? p.launch[0] ? `The cannon is at ${p.launch[0] / p.unit} and the basket at ${p.hoop[0] / p.unit}. How much power does it take?` : `The basket is at ${p.hoop[0] / p.unit} on the number line. Pick the power that lands there.`
    : `The hoop is ${p.hoop[0]} metres away and ${p.hoop[1]} metres up, over the wall${wind(p)}`,
  answer: (p) => `${p.angles.length > 1 ? `${p.solution.angle}°, ` : ''}power ${p.solution.power}`,
  given: (p, s) => `${p.angles.length > 1 ? `${s.angle}°, ` : ''}power ${s.power}`,
  calculator: true,
  place: (p) => (p.angles.length > 1 ? undefined : (s, v) => (Number.isInteger(v) && v >= 1 && v <= p.powers ? { ...s, power: v } : null)),
  tries: 3,
  help: (p) => (p.unit && p.launch[0] ? 'Count the steps from the cannon to the basket' : ''),
  hint: (p, s) => ({ scored: '', short: 'Too short.', long: 'Too far.', wall: 'It hit the wall.', rim: 'Off the rim, so close!' })[fly(p, s).end] + ' Change it and try again.',
  View,
});
