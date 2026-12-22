import { useRef, useState } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import { haptic } from '../../kit/host';
import { cx, dropAt, pointIn, Svg, track } from '../../kit/ui';

/** Pairs that belong together; the right sides are shown in the given order. */
interface Puzzle { pairs: [string, string][]; order: number[] }
/** For each left side, the right side it is joined to. */
type State = (number | null)[];

const WORDS = ['zero', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten'];
const DECIMALS: [string, string][] = [['1/2', '0.5'], ['1/4', '0.25'], ['3/4', '0.75'], ['1/5', '0.2'], ['2/5', '0.4'], ['1/10', '0.1'], ['3/10', '0.3'], ['4/5', '0.8']];
const W = 520, ROW = 96, CARD = 190, HIGH = 80;

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  const svg = useRef<SVGGElement>(null);
  /** The left card being joined, and where the finger is. */
  const [from, setFrom] = useState<{ i: number; x: number; y: number } | null>(null);
  const y = (row: number) => row * ROW + ROW / 2;
  const join = (i: number, r: number) => { haptic('LIGHT'); set((old) => old.map((v, k) => (k === i ? r : v === r ? null : v))); setFrom(null); };
  const start = (i: number, e: PointerEvent) => {
    if (!live) return;
    e.preventDefault();
    const at = (m: PointerEvent) => pointIn(svg.current!.ownerSVGElement!, m);
    setFrom({ i, x: CARD, y: y(i) });
    let moved = false;
    track(e, (m) => { moved = true; setFrom({ i, ...at(m) }); }, (u) => {
      const place = dropAt(u);
      if (place) join(i, Number(place));
      // After a tap the card stays picked, for a tap on its partner.
      else setFrom(moved && at(u).x > CARD ? null : { i, x: CARD, y: y(i) });
    });
  };
  const card = (text: string, x: number, row: number, color: string, more: object) => (
    <g key={`${x}.${row}`} {...more}>
      <rect x={x} y={y(row) - HIGH / 2} width={CARD} height={HIGH} rx={14} fill="var(--card)" stroke={color} stroke-width={4} />
      <text x={x + CARD / 2} y={y(row)} text-anchor="middle" dominant-baseline="central" font-size={text.length > 9 ? 26 : 34} font-weight={700} fill="var(--text)">{text}</text>
    </g>
  );
  const color = (i: number | null) => (i === null || i < 0 ? '#46546b' : live ? '#8fb8ff' : s[i] === i ? '#8bd17c' : '#ff8a80');
  return (
    <Svg w={W} h={p.pairs.length * ROW} label="Two rows of cards">
      <g ref={svg}>
        {s.map((r, i) => r !== null && <line key={i} x1={CARD} y1={y(i)} x2={W - CARD} y2={y(p.order.indexOf(r))} stroke={color(i)} stroke-width={8} stroke-linecap="round" />)}
        {from && <line x1={CARD} y1={y(from.i)} x2={from.x} y2={from.y} stroke="#ffc857" stroke-width={8} stroke-linecap="round" pointer-events="none" />}
        {p.pairs.map(([left], i) => card(left, 0, i, from?.i === i ? '#ffc857' : s[i] !== null ? color(i) : '#46546b', { class: cx('grab'), onPointerDown: (e: PointerEvent) => start(i, e) }))}
        {p.order.map((r, row) => card(p.pairs[r][1], W - CARD, row, s.includes(r) ? color(s.indexOf(r)) : '#46546b', { 'data-drop': r, onClick: () => from && live && join(from.i, r) }))}
      </g>
    </Svg>
  );
}

export default game<Puzzle, State>({
  make(r, g) {
    const n = g.n, pairs: [string, string][] = [];
    while (pairs.length < 4) {
      let pair: [string, string];
      if (n <= 0) { const k = r.int(0, 10); pair = [WORDS[k], String(k)]; }
      else if (n >= 5 && r.bool()) pair = r.pick(DECIMALS);
      else if (g.mulMax > 0 && r.bool()) { const a = r.int(2, g.mulMax), b = r.int(2, g.mulMax); pair = [`${a} × ${b}`, String(a * b)]; }
      else { const max = Math.min(g.addMax / 2, 500), a = r.int(1, max), b = r.int(1, max); pair = [`${a} + ${b}`, String(a + b)]; }
      if (!pairs.some(([a, b]) => a === pair[0] || b === pair[1])) pairs.push(pair);
    }
    return { pairs, order: r.mix([0, 1, 2, 3]) };
  },
  begin: (p) => p.pairs.map(() => null),
  check: (_, s) => s.every((r, i) => r === i),
  solve: (p) => p.pairs.map((_, i) => i),
  prompt: () => 'Match each pair',
  answer: (p) => p.pairs.map(([a, b]) => `${a} = ${b}`).join('; '),
  given: (p, s) => p.pairs.map(([a], i) => `${a} = ${s[i] === null ? '–' : p.pairs[s[i]!][1]}`).join('; '),
  ready: (_, s) => s.every((r) => r !== null),
  tries: 2,
  help: () => 'Draw a line from each card to its partner',
  hint: (_, s) => { const k = s.filter((r, i) => r === i).length; return `${k} of ${s.length} ${k === 1 ? 'is' : 'are'} right. One more try.`; },
  View,
});
