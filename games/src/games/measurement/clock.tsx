import { game, type ViewProps } from '../../kit/game';
import { pointIn, Svg, track } from '../../kit/ui';

/** Set a clock: to a time, or to one some minutes after another. */
interface Puzzle { time: number; from?: number }
/** Minutes after twelve, less than twelve hours. */
type State = number;

const HALF = 720;
export const clock = (minutes: number) => `${((Math.floor(minutes / 60) + 11) % 12) + 1}:${String(minutes % 60).padStart(2, '0')}`;
const wrap = (v: number, by: number) => ((v % by) + by) % by;

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  const drag = (e: PointerEvent) => {
    if (!live) return;
    e.preventDefault();
    const svg = e.currentTarget as SVGSVGElement;
    const turn = (m: PointerEvent) => { const at = pointIn(svg, m); return wrap((Math.atan2(at.x - 150, 150 - at.y) * 180) / Math.PI, 360); };
    const start = pointIn(svg, e), apart = (a: number, b: number) => Math.abs(wrap(a - b + 180, 360) - 180), at0 = turn(e);
    // The short hand only near itself: everywhere else it is the long one that moves.
    const hour = Math.hypot(start.x - 150, start.y - 150) < 78 && apart(at0, s / 2) <= apart(at0, (s % 60) * 6);
    const to = (m: PointerEvent) => {
      const a = turn(m);
      set((old) => {
        const min = old % 60;
        if (hour) return wrap(Math.round((a - min / 2) / 30) * 60 + min, HALF);
        // Past twelve the hour goes along, as on a real clock.
        let by = wrap(Math.round(a / 30) * 5, 60) - min;
        if (by > 30) by -= 60;
        if (by <= -30) by += 60;
        return wrap(old + by, HALF);
      });
    };
    if (!hour) to(e);
    track(e, to, () => {});
  };
  const face = live ? '#8fb8ff' : s === p.time ? '#8bd17c' : '#ff8a80';
  const hand = (deg: number, long: number, wide: number, color: string) => <g class="hand" style={{ transform: `rotate(${deg}deg)`, transformOrigin: '150px 150px' }}><line x1={150} y1={150} x2={150} y2={150 - long} stroke={color} stroke-width={wide} stroke-linecap="round" /><circle cx={150} cy={150 - long} r={wide} fill={color} /></g>;
  return (
    <Svg w={300} h={300} label="A clock" class="fill grab" onPointerDown={drag}>
      <circle cx={150} cy={150} r={142} fill="#f6f9fd" stroke={face} stroke-width={10} />
      {Array.from({ length: 60 }, (_, i) => <line key={i} x1={150} x2={150} y1={16} y2={i % 5 ? 21 : 27} stroke="#5a6d8f" stroke-width={i % 5 ? 1.5 : 4} transform={`rotate(${i * 6} 150 150)`} />)}
      {Array.from({ length: 12 }, (_, i) => { const t = ((i + 1) * Math.PI) / 6; return <text key={i} x={150 + Math.sin(t) * 106} y={151 - Math.cos(t) * 106} font-size={26} font-weight={700} text-anchor="middle" dominant-baseline="central" fill="#1b2333">{i + 1}</text>; })}
      {hand(s / 2, 62, 11, '#c04a6b')}
      {hand((s % 60) * 6, 112, 7, '#3a6fd0')}
      <circle cx={150} cy={150} r={9} fill="#1b2333" />
    </Svg>
  );
}

/** Times to the half hour in grade 1, the quarter in grade 2, then five minutes. */
export default game<Puzzle, State>({
  make(r, g) {
    const step = g.n === 1 ? 30 : g.n === 2 ? 15 : 5, time = r.int(1, HALF / step - 1) * step;
    if (g.n < 3 || r.bool()) return { time };
    const later = r.int(2, g.n === 3 ? 12 : 30) * 5;
    return { time, from: wrap(time - later, HALF) };
  },
  begin: () => 0,
  check: (p, s) => s === p.time,
  solve: (p) => p.time,
  prompt: (p) => (p.from === undefined ? `Set the clock to ${clock(p.time)}` : `It is ${clock(p.from)}. Set the clock to ${wrap(p.time - p.from, HALF)} minutes later`),
  answer: (p) => clock(p.time),
  given: (_, s) => clock(s),
  ready: () => true,
  tries: 2,
  help: () => 'Drag the hands. The short one shows the hour.',
  hint: (p, s) => (s % 60 === p.time % 60 ? 'Look at the short hand again.' : 'Look at the long hand again.'),
  View,
});
