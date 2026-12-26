import { useEffect } from 'preact/hooks';
import { useRun } from '../../kit/animate';
import { game, type ViewProps } from '../../kit/game';
import type { Rng } from '../../kit/rng';
import { Read } from '../../kit/read';
import { Button, cx, Split, Stepper, Svg } from '../../kit/ui';

/** A light the car reaches so many ticks after leaving; green at tick first, then every so many ticks. */
interface Light { at: number; every: number; first: number; metres?: number }
interface Puzzle { style: 'beat' | 'skip' | 'clock' | 'cycles' | 'rate'; lights: Light[]; last: number; speed?: number; clock?: number; /** When the light turns green, in words that take some counting. */ how?: string }

const green = (l: Light, tick: number) => tick >= l.first && (l.every === 0 ? tick === l.first : (tick - l.first) % l.every === 0);
const right = (p: Puzzle, start: number) => p.lights.every((l) => green(l, start + l.at));
const time = (p: Puzzle, tick: number) => { const m = p.clock! + tick * 5; return `${((Math.floor(m / 60) + 11) % 12) + 1}:${String(m % 60).padStart(2, '0')}`; };
const starts = (p: Puzzle) => Array.from({ length: p.last }, (_, i) => i + 1);
const when = (p: Puzzle, start: number) => (p.style === 'clock' ? time(p, start) : `${p.style === 'beat' ? 'beat' : 'tick'} ${start}`);

function rule(p: Puzzle, l: Light): string {
  if (p.style === 'clock') return `green at ${time(p, l.first)}, then every ${l.every * 5} minutes`;
  if (p.style === 'beat') return `green ${p.how}`;
  const away = p.style === 'rate' ? `${l.metres} m away` : `${l.at} ticks away`;
  return `${away}, green ${l.first ? `at tick ${l.first}, then ` : ''}every ${l.every} ticks`;
}

/** What the child reads to work it out. */
const clues = (p: Puzzle) => [...(p.speed ? [`The car drives ${p.speed} m per tick`] : []), ...p.lights.map((l, i) => `${p.lights.length > 1 ? `Light ${i + 1}: ` : 'The light: '}${rule(p, l)}`)];

function View({ p, s, set, finish, live, prefs }: ViewProps<Puzzle, number>) {
  const { at, started, run, reset } = useRun(live, prefs.reducedMotion);
  useEffect(() => { if (live) reset(); }, [s]);
  const end = Math.max(...p.lights.map((l) => l.at), 1), red = p.lights.find((l) => !green(l, s + l.at)), stop = red ? red.at : end;
  // The clock runs up to the start, and then the car drives until a red light stops it.
  const wait = Math.min(s, 8), driven = Math.max(0, Math.min(stop + (red ? 0 : 0.6), at - wait)), busy = !live || started;
  const now = at === 0 ? 0 : Math.min(s, Math.floor((at / wait) * s)) + Math.floor(driven);
  const single = p.lights.length === 1 && p.lights[0].at === 0, X = (t: number) => (single ? 90 + t * 300 : 70 + (t / end) * 440);
  return (
    <Split board={
      <Svg w={600} h={250} label="A road with traffic lights">
        <rect y={165} width={600} height={60} fill="#3a4250" /><path d="M0 195 H600" stroke="#ffc857" stroke-width={4} stroke-dasharray="24 18" />
        <text x={300} y={34} text-anchor="middle" font-size={28} font-weight={700} fill="var(--text)">{p.style === 'clock' ? time(p, now) : now}</text>
        {p.lights.map((l, i) => {
          const passed = at > 0 && driven >= l.at && at >= wait, ok = green(l, s + l.at), x = X(l.at) + 34;
          return (
            <g key={i}>
              <line x1={x} x2={x} y1={100} y2={166} stroke="#90a4ae" stroke-width={6} /><rect x={x - 17} y={48} width={34} height={62} rx={9} fill="#1b2333" stroke="#90a4ae" stroke-width={2} />
              <circle cx={x} cy={65} r={11} fill={passed && !ok ? '#ff5c5c' : '#5a2a2a'} /><circle cx={x} cy={93} r={11} fill={passed && ok ? '#6fe06f' : '#2a4a2a'} />
              {p.lights.length > 1 && <text x={x + 28} y={82} font-size={20} font-weight={700} fill="var(--dim)">{i + 1}</text>}
            </g>
          );
        })}
        <text x={X(driven)} y={196} text-anchor="middle" font-size={52} transform={`matrix(-1 0 0 1 ${2 * X(driven)} 0)`}>🚗</text>
      </Svg>
    }>
      <ul class={cx('clues', clues(p).length > 3 && 'many')}>
        {clues(p).map((t) => <li key={t}><Read text={t} /></li>)}
      </ul>
      <Stepper name="Leave at" text={when(p, s)} value={s} min={1} max={p.last} leap={p.last > 20 ? 10 : undefined} disabled={busy} onChange={set} />
      {live && <Button kind="go wide" disabled={busy} onTap={() => run(wait + stop + 0.6, 700 + (wait + stop) * 180, () => { finish(s); setTimeout(reset, 1200); })}>Go</Button>}
    </Split>
  );
}

/** For JK to beat 10 and SK to 15: the beat itself, or the one after, before or between others. */
const BEATS = [10, 15].map((last) => Array.from({ length: last }, (_, i) => i + 1).flatMap((k): [string, number][] => [
  [`on beat ${k}`, k],
  ...(k > 1 ? [[`one beat after beat ${k - 1}`, k] as [string, number]] : []),
  ...(k > 2 ? [[`two beats after beat ${k - 2}`, k] as [string, number]] : []),
  ...(k < last ? [[`one beat before beat ${k + 1}`, k] as [string, number]] : []),
  ...(k > 1 && k < last ? [[`between beat ${k - 1} and beat ${k + 1}`, k] as [string, number]] : []),
]));

/** Grades 1 and 2: how long the car takes, and the steps to count in. */
const SKIPS = [[3, 4, 5, 6, 10], [4, 5, 6, 8, 10]].map((steps) => steps.flatMap((every) => Array.from({ length: 9 }, (_, i) => ({ at: i + 1, every }))));

function draw(r: Rng, n: number): Puzzle {
  if (n <= 0) { const last = n < 0 ? 10 : 15, [how, first] = r.deal(BEATS[n + 1]); return { style: 'beat', how, lights: [{ at: 0, every: 0, first }], last }; }
  if (n <= 2) return { style: 'skip', lights: [{ ...r.deal(SKIPS[n - 1]), first: 0 }], last: n === 1 ? 24 : 30 };
  if (n === 3) return { style: 'clock', lights: [{ at: r.int(1, 7), every: r.pick([3, 4, 6]), first: r.int(0, 2) }], last: 12, clock: r.int(7, 16) * 60 + r.int(0, 11) * 5 };
  const count = n === 5 || n === 8 ? 3 : 2;
  const ats = [r.int(1, 5)];
  while (ats.length < count) ats.push(ats[ats.length - 1] + r.int(1, 7));
  if (n <= 5) { const every = r.shuffle([2, 3, 4, 5, 6]); return { style: 'cycles', lights: ats.map((at, i) => ({ at, every: every[i], first: 0 })), last: n === 4 ? 30 : 60 }; }
  const speed = r.pick(n === 6 ? [2, 3, 4, 5] : n === 7 ? [1.5, 2.5, 3.5, 4.5] : [2.5, 4, 7.5]);
  return { style: 'rate', speed, lights: ats.map((at) => ({ at, every: r.int(3, 6), first: n === 8 ? r.int(0, 3) : 0, metres: at * speed })), last: n === 6 ? 40 : n === 7 ? 50 : 60 };
}

function question(p: Puzzle): string {
  const l = p.lights[0];
  if (p.style === 'beat') return `The light turns green ${p.how}. When should the car go?`;
  if (p.style === 'skip') return `The light is green every ${l.every} ticks. The car takes ${l.at} ticks to get there. When can it leave?`;
  if (p.style === 'clock') return `It is ${time(p, 0)}. The drive to the light takes ${l.at * 5} minutes. When should you leave?`;
  return 'When should the car leave, so that every light is green when it gets there?';
}

/** Choose when the car leaves, so that every light is green when it gets there. */
export default game<Puzzle, number>({
  // Possible, and not so easy that most starts work.
  make: (r, g) => r.until(() => draw(r, g.n), (p) => { const k = starts(p).filter((t) => right(p, t)).length; return k > 0 && k * 3 <= p.last; }, 2000),
  begin: (p) => starts(p).find((t) => !right(p, t))!,
  check: right,
  solve: (p) => starts(p).find((t) => right(p, t))!,
  prompt: question,
  say: (p) => (p.lights.length > 1 ? [question(p), ...clues(p)] : question(p)),
  answer: (p) => starts(p).filter((t) => right(p, t)).slice(0, 4).map((t) => when(p, t)).join(' or '),
  given: when,
  calculator: true,
  place: (p) => (p.style === 'clock' ? undefined : (_, v) => (Number.isInteger(v) && v >= 1 && v <= p.last ? v : null)),
  tries: 3,
  hint: (p, s) => `Light ${p.lights.findIndex((l) => !green(l, s + l.at)) + 1} was red. Change it and try again.`,
  View,
});
