import { useEffect } from 'preact/hooks';
import { useRun } from '../../kit/animate';
import { game, type ViewProps } from '../../kit/game';
import type { Rng } from '../../kit/rng';
import { Button, Split, Stepper, Svg } from '../../kit/ui';

type Thing = [icon: string, name: string, floats: boolean];
type Puzzle =
  | { kind: 'float'; things: Thing[] }
  /** The block slides push × 2 ÷ grip metres and has to stop between from and to. */
  | { kind: 'friction'; fixed: number | null; from: number; to: number; solution: State }
  /** A bulb glows when all of its switches are closed; only the bulbs in lit may. */
  | { kind: 'circuit'; switches: number; bulbs: number[][]; lit: number[]; solution: State }
  /** A load at so many marks left of the middle, and weights to put on the right. */
  | { kind: 'lever'; load: number; at: number; weights: number[]; solution: State }
  /** A bar with the load at one end and a push at the other; the support goes in between. */
  | { kind: 'fulcrum'; load: number; push: number; bar: number; solution: State };
/** What is picked (things, closed switches), which one (floor, weight) and how much (push, mark). */
interface State { picks: number[]; which: number; much: number }

const FLOAT: Thing[] = ([['🍃', 'leaf'], ['🦆', 'toy duck'], ['🍎', 'apple'], ['🍼', 'empty bottle'], ['🏐', 'ball'], ['🎃', 'pumpkin'], ['🍊', 'orange'], ['⛵', 'toy boat'], ['🍋', 'lemon'], ['🎈', 'balloon'], ['✏️', 'pencil'], ['🏀', 'basketball'], ['🥒', 'cucumber'], ['🌰', 'acorn'], ['🍉', 'watermelon'], ['🎾', 'tennis ball']] as const).map(([i, n]) => [i, n, true]);
const SINK: Thing[] = ([['🔑', 'key'], ['💍', 'ring'], ['🥄', 'spoon'], ['🔨', 'hammer'], ['✂️', 'scissors'], ['🔩', 'bolt'], ['💎', 'gem'], ['⚓', 'anchor'], ['🔧', 'wrench'], ['🔔', 'bell'], ['🍴', 'fork'], ['🎳', 'bowling ball'], ['🏺', 'clay pot'], ['📎', 'paper clip'], ['🐚', 'shell'], ['⛓️', 'chain']] as const).map(([i, n]) => [i, n, false]);
const FLOORS = [{ name: 'ice', grip: 0.5, color: '#bfe6ff' }, { name: 'wood', grip: 1, color: '#b98b5e' }, { name: 'carpet', grip: 2, color: '#a55a6f' }];
const BULBS = [{ name: 'red', color: '#ff5c5c' }, { name: 'green', color: '#5fd068' }, { name: 'blue', color: '#5c9cff' }];
const MARKS = 6;

const slide = (s: State) => (s.much * 2) / FLOORS[s.which].grip;
const glowing = (p: { bulbs: number[][] }, closed: number[]) => p.bulbs.flatMap((b, i) => (b.every((k) => closed.includes(k)) ? [i] : []));
/** Above 0 when the load's side goes down, below 0 for the other side, 0 in balance. */
function tilt(p: Puzzle, s: State): number {
  if (p.kind === 'lever') return p.load * p.at - p.weights[s.which] * s.much;
  return p.kind === 'fulcrum' ? p.load * s.much - p.push * (p.bar - s.much) : 0;
}
const nothing: State = { picks: [], which: 0, much: 0 };
const toggle = (s: State, k: number): State => ({ ...s, picks: s.picks.includes(k) ? s.picks.filter((x) => x !== k) : [...s.picks, k].sort((a, b) => a - b) });

function Float({ p, s, at, tap }: { p: Puzzle & { kind: 'float' }; s: State; at: number; tap?: (i: number) => void }) {
  const n = p.things.length, w = 150, t = Math.min(1, at);
  return (
    <Svg w={n * w} h={330} label="Things above a tank of water">
      <rect x={6} y={150} width={n * w - 12} height={174} rx={10} fill="#2b6cb0" /><path d={`M6 100 V310 Q6 324 20 324 H${n * w - 20} Q${n * w - 6} 324 ${n * w - 6} 310 V100`} fill="none" stroke="#b0bec5" stroke-width={6} />
      {p.things.map(([icon, name, floats], i) => {
        const on = s.picks.includes(i), y = 52 + t * (floats ? 100 : 230);
        return (
          <g key={i} onClick={tap && (() => tap(i))} style={{ cursor: 'pointer' }} role="button" aria-label={name} aria-pressed={on}>
            <rect x={i * w + 14} y={6} width={w - 28} height={86} rx={14} fill={on ? '#ffc85733' : '#0b4a4499'} stroke={on ? 'var(--gold)' : 'var(--line)'} stroke-width={on ? 5 : 2} />
            <text x={(i + 0.5) * w} y={y} text-anchor="middle" dominant-baseline="central" font-size={56}>{icon}</text>
            <text x={(i + 0.5) * w} y={120} text-anchor="middle" font-size={21} fill="var(--text)">{name}</text>
          </g>
        );
      })}
    </Svg>
  );
}

function Friction({ p, s, at }: { p: Puzzle & { kind: 'friction' }; s: State; at: number }) {
  const end = Math.max(p.to * 1.3, 10), u = 520 / end, t = Math.min(1, at), x = Math.min(end * 1.04, slide(s) * (1 - (1 - t) ** 2)), step = end > 25 ? 5 : end > 12 ? 2 : 1;
  return (
    <Svg w={600} h={230} label="A block on a floor">
      <rect y={150} width={600} height={34} fill={FLOORS[s.which].color} />
      <rect x={50 + p.from * u} y={95} width={(p.to - p.from) * u} height={55} fill="#8bd17c66" stroke="#8bd17c" stroke-width={2} />
      {Array.from({ length: Math.floor(end / step) + 1 }, (_, i) => <g key={i}><line x1={50 + i * step * u} x2={50 + i * step * u} y1={184} y2={194} stroke="var(--dim)" stroke-width={2} /><text x={50 + i * step * u} y={214} text-anchor="middle" font-size={18} fill="var(--dim)">{i * step}</text></g>)}
      <rect x={20 + x * u} y={110} width={30} height={40} rx={6} fill="#ffc857" stroke="#1b2333" stroke-width={2} />
      {at === 0 && <path d={`M${16 - s.much} 130 h-${2 + s.much} M16 130 l-9 -7 v14 z`} stroke="#ff9f5a" stroke-width={5} fill="#ff9f5a" />}
      <text x={300} y={40} text-anchor="middle" font-size={22} fill="var(--text)">{t === 1 ? `It slid ${slide(s)} m on ${FLOORS[s.which].name}` : ''}</text>
    </Svg>
  );
}

function Wires({ p, s, at }: { p: Puzzle & { kind: 'circuit' }; s: State; at: number }) {
  const on = at >= 1 ? glowing(p, s.picks) : [];
  return (
    <Svg w={520} h={330} label="A battery, switches and three bulbs">
      <path d="M50 120 V55 M50 210 V275 M50 55 V275" stroke="#90a4ae" stroke-width={5} /><path d="M480 55 V310 H20 V165" fill="none" stroke="#90a4ae" stroke-width={5} />
      <rect x={8} y={128} width={64} height={74} rx={8} fill="#3a4a66" stroke="#90a4ae" stroke-width={3} /><text x={40} y={166} text-anchor="middle" dominant-baseline="central" font-size={36}>🔋</text>
      {p.bulbs.map((b, i) => {
        const y = 55 + i * 110, lit = on.includes(i), c = BULBS[i];
        return (
          <g key={i}>
            <line x1={50} x2={480} y1={y} y2={y} stroke={lit ? '#ffc857' : '#90a4ae'} stroke-width={5} />
            {b.map((k, j) => {
              const x = 130 + j * 110, closed = s.picks.includes(k);
              return <g key={k}><rect x={x - 32} y={y - 30} width={64} height={60} fill="var(--bg)" /><line x1={x - 32} y1={y} x2={closed ? x + 32 : x + 20} y2={closed ? y : y - 28} stroke={closed ? '#ffc857' : '#90a4ae'} stroke-width={6} stroke-linecap="round" /><circle cx={x - 32} cy={y} r={6} fill="#eef2f7" /><circle cx={x + 32} cy={y} r={6} fill="#eef2f7" /><text x={x} y={y + 26} text-anchor="middle" font-size={24} font-weight={700} fill="var(--text)">{k + 1}</text></g>;
            })}
            <circle cx={400} cy={y} r={30} fill={lit ? c.color : '#1b2333'} stroke={c.color} stroke-width={5} />{lit && <circle cx={400} cy={y} r={42} fill={c.color} opacity={0.3} />}
            <text x={400} y={y} text-anchor="middle" dominant-baseline="central" font-size={17} font-weight={700} fill={lit ? '#1b2333' : 'var(--text)'}>{c.name}</text>
          </g>
        );
      })}
    </Svg>
  );
}

function Lever({ p, s, at }: { p: Puzzle & { kind: 'lever' | 'fulcrum' }; s: State; at: number }) {
  const free = p.kind === 'fulcrum', u = free ? 48 : 44, cx = free ? 60 + s.much * u : 300, turn = -Math.sign(tilt(p, s)) * Math.min(1, at) * 9;
  const marks = free ? Array.from({ length: p.bar + 1 }, (_, i) => i - s.much) : Array.from({ length: MARKS * 2 + 1 }, (_, i) => i - MARKS);
  const box = (x: number, t: string, color: string) => <g><rect x={x - 32} y={82} width={64} height={52} rx={8} fill={color} /><text x={x} y={109} text-anchor="middle" dominant-baseline="central" font-size={19} font-weight={700} fill="#1b2333">{t}</text></g>;
  return (
    <Svg w={600} h={270} label="A lever">
      <g transform={`rotate(${turn} ${cx} 142)`}>
        <rect x={cx + marks[0] * u - 14} y={134} width={(marks.length - 1) * u + 28} height={15} rx={6} fill="#8fb8ff" />
        {marks.map((m) => <g key={m}><line x1={cx + m * u} x2={cx + m * u} y1={134} y2={149} stroke="#1b2333" stroke-width={2} /><text x={cx + m * u} y={168} text-anchor="middle" font-size={17} fill="var(--dim)">{m === 0 ? '' : Math.abs(m)}</text></g>)}
        {free ? <>{box(cx - s.much * u, `${p.load} N`, '#ff9f5a')}<g><text x={cx + (p.bar - s.much) * u - 6} y={66} text-anchor="middle" font-size={19} font-weight={700} fill="#8bd17c">{p.push} N</text><path d={`M${cx + (p.bar - s.much) * u} 76 v42 l-11 -14 m11 14 l11 -14`} stroke="#8bd17c" stroke-width={6} fill="none" /></g></>
          : <>{box(cx - p.at * u, `${p.load} kg`, '#ff9f5a')}{box(cx + s.much * u, `${p.weights[s.which]} kg`, '#8bd17c')}</>}
      </g>
      <path d={`M${cx} 150 l-34 74 h68 z`} fill="#5a6d8f" /><rect y={224} width={600} height={10} fill="#3a4250" />
    </Svg>
  );
}

const right = (p: Puzzle, s: State): boolean => {
  if (p.kind === 'float') return p.things.every(([, , floats], i) => floats === s.picks.includes(i));
  if (p.kind === 'friction') return (p.fixed === null || p.fixed === s.which) && slide(s) >= p.from && slide(s) <= p.to;
  if (p.kind === 'circuit') return String(glowing(p, s.picks)) === String(p.lit);
  return tilt(p, s) === 0 && s.much > 0 && (p.kind !== 'fulcrum' || s.much < p.bar);
};

function View({ p, s, set, finish, live, prefs }: ViewProps<Puzzle, State>) {
  const { at, started, run, reset } = useRun(live, prefs.reducedMotion);
  useEffect(() => { if (live) reset(); }, [s]);
  const busy = !live || started, much = (v: number) => set((old) => ({ ...old, much: v }));
  const choose = (names: string[]) => <div class="row blocks">{names.map((n, i) => <Button key={n} kind={s.which === i ? 'on' : undefined} disabled={busy} onTap={() => set((old) => ({ ...old, which: i }))}>{n}</Button>)}</div>;
  return (
    <Split board={p.kind === 'float' ? <Float p={p} s={s} at={at} tap={busy ? undefined : (i) => set((old) => toggle(old, i))} /> : p.kind === 'friction' ? <Friction p={p} s={s} at={at} /> : p.kind === 'circuit' ? <Wires p={p} s={s} at={at} /> : <Lever p={p} s={s} at={at} />}>
      {p.kind === 'friction' && <>{p.fixed === null && choose(FLOORS.map((f) => f.name))}<Stepper name="Push" text={`Push ${s.much}`} value={s.much} min={1} max={10} disabled={busy} onChange={much} /></>}
      {p.kind === 'circuit' && <div class="row blocks">{Array.from({ length: p.switches }, (_, k) => <Button key={k} label={`Switch ${k + 1}`} kind={s.picks.includes(k) ? 'on' : undefined} disabled={busy} onTap={() => set((old) => toggle(old, k))}>{k + 1}</Button>)}</div>}
      {p.kind === 'lever' && <>{p.weights.length > 1 && choose(p.weights.map((w) => `${w} kg`))}<Stepper name="Place" text={`Mark ${s.much}`} value={s.much} min={1} max={MARKS} disabled={busy} onChange={much} /></>}
      {p.kind === 'fulcrum' && <Stepper name="Support" text={`${s.much} m`} value={s.much} min={1} max={p.bar - 1} disabled={busy} onChange={much} />}
      {live && <Button kind="go wide" disabled={busy} onTap={() => run(1, 1100, () => { finish(s); setTimeout(reset, 1200); })}>{p.kind === 'float' ? 'Drop' : p.kind === 'circuit' ? 'Switch on' : p.kind === 'friction' ? 'Push' : 'Let go'}</Button>}
    </Split>
  );
}

const float = (r: Rng, count: number): Puzzle => {
  const f = r.int(1, count - 1);
  return { kind: 'float', things: r.shuffle([...r.shuffle(FLOAT).slice(0, f), ...r.shuffle(SINK).slice(0, count - f)]) };
};
function friction(r: Rng, free: boolean): Puzzle {
  const solution = { ...nothing, which: r.dealt(0, 2), much: r.dealt(2, 10) }, d = slide(solution);
  return { kind: 'friction', fixed: free ? null : solution.which, from: d - 0.5, to: d + 0.5, solution };
}
function circuit(r: Rng, switches: number, each: number): Puzzle {
  const all = Array.from({ length: switches }, (_, i) => i);
  const bulbs = BULBS.map(() => r.shuffle(all).slice(0, each).sort());
  // What some switches light, so that it can be done.
  const picks = r.until(() => all.filter(() => r.bool()), (c) => glowing({ bulbs }, c).length > 0);
  return { kind: 'circuit', switches, bulbs, lit: glowing({ bulbs }, picks), solution: { ...nothing, picks } };
}
function lever(r: Rng, count: number): Puzzle {
  const weights = r.shuffle([1, 2, 3, 4, 5, 6]).slice(0, count).sort();
  const [load, at, which, much] = r.until(() => { const w = r.int(0, weights.length - 1), m = r.int(1, MARKS), a = r.int(1, 5); return [(weights[w] * m) / a, a, w, m]; }, ([l]) => Number.isInteger(l) && l < 10);
  return { kind: 'lever', load, at, weights, solution: { ...nothing, which, much } };
}
const fulcrum = (r: Rng): Puzzle => r.until(() => {
  const bar = r.pick([6, 8, 9, 10]), much = r.int(1, Math.floor(bar / 2) - 1), push = r.int(1, 18) * 25;
  return { kind: 'fulcrum' as const, load: (push * (bar - much)) / much, push, bar, solution: { ...nothing, much } };
}, (p) => p.load <= 2000 && Number.isInteger(p.load));

/** Every grade has more than one experiment, the newest of them most often. */
function make(r: Rng, n: number): Puzzle {
  const pushed = () => friction(r, n > 2), wires = () => circuit(r, 5, 2), three = () => lever(r, 3), support = () => fulcrum(r);
  // The same function twice comes twice as often.
  const kinds: Record<number, (() => Puzzle)[]> = {
    2: [pushed, pushed, () => float(r, 4), () => float(r, 5)],
    3: [pushed, pushed, () => circuit(r, 3, 1), () => float(r, 5)],
    4: [() => circuit(r, 4, 1), () => circuit(r, 4, 2), pushed, () => lever(r, 1)],
    5: [() => lever(r, 1), () => lever(r, 2), () => circuit(r, 4, 2), pushed],
    6: [wires, wires, () => lever(r, 2), () => lever(r, 3)],
    7: [three, three, wires, support],
    8: [support, support, three, wires],
  };
  return n <= 1 ? float(r, n + 3) : r.deal(kinds[n])();
}

const list = (names: string[]) => names.join(' and ') || 'nothing';
function said(p: Puzzle, s: State): string {
  switch (p.kind) {
    case 'float': return `${list(p.things.filter((_, i) => s.picks.includes(i)).map(([, n]) => n))} will float`;
    case 'friction': return `push ${s.much} on ${FLOORS[s.which].name}`;
    case 'circuit': return s.picks.length ? `closed ${list(s.picks.map((k) => String(k + 1)))}` : 'no switch closed';
    case 'lever': return `${p.weights[s.which]} kg on mark ${s.much}`;
    case 'fulcrum': return `${s.much} m from the load`;
  }
}

/** Set up an experiment, run it and see what happens. */
export default game<Puzzle, State>({
  make: (r, g) => make(r, g.n),
  begin(p) {
    if (p.kind === 'friction') return { ...nothing, which: p.fixed ?? 2, much: 1 };
    if (p.kind === 'lever') return { ...nothing, much: [1, 2].find((much) => !right(p, { ...nothing, much }))! };
    return p.kind === 'fulcrum' ? { ...nothing, much: p.bar - 1 } : nothing;
  },
  check: right,
  solve: (p) => (p.kind === 'float' ? { ...nothing, picks: p.things.flatMap(([, , f], i) => (f ? [i] : [])) } : p.solution),
  prompt(p) {
    switch (p.kind) {
      case 'float': return 'Which things will float? Tap them, then drop them in the water.';
      case 'friction': return p.fixed === null ? 'Make the block stop in the green zone. Pick the floor and how hard to push.' : `Push the block so that it stops in the green zone on ${FLOORS[p.fixed].name}`;
      case 'circuit': return `Close switches so that only the ${list(p.lit.map((i) => BULBS[i].name))} ${p.lit.length === 1 ? 'bulb lights' : 'bulbs light'} up`;
      case 'lever': return `Balance the ${p.load} kg load with ${p.weights.length > 1 ? 'a weight' : 'the weight'} on the right side`;
      case 'fulcrum': return `A push of ${p.push} newtons has to balance ${p.load} newtons. Where does the support go?`;
    }
  },
  answer: (p) => said(p, p.kind === 'float' ? { ...nothing, picks: p.things.flatMap(([, , f], i) => (f ? [i] : [])) } : p.solution),
  given: said,
  tries: 3,
  hint(p, s) {
    if (p.kind === 'float') return 'Look at what floated and what sank, then try again.';
    if (p.kind === 'friction') return `${slide(s) < p.from ? 'Too short' : 'Too far'}. Change it and try again.`;
    if (p.kind === 'circuit') return 'Not only those bulbs. Change the switches and try again.';
    return `The ${tilt(p, s) > 0 ? 'left' : 'right'} side is too heavy. Change it and try again.`;
  },
  View,
});
