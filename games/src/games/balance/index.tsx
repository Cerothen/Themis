import { game, type ViewProps } from '../../kit/game';
import { num } from '../../kit/quiz';
import { Drag, Svg } from '../../kit/ui';

/** times × ? + plus = total, with weights to choose from. */
interface Puzzle { times: number; plus: number; total: number; answer: number; tray: number[] }

const left = (p: Puzzle, x: number | null) => p.times * (x ?? 0) + p.plus;
const equation = (p: Puzzle) => `${p.times === 1 ? '' : `${p.times} × `}?${p.plus > 0 ? ` + ${p.plus}` : p.plus < 0 ? ` − ${-p.plus}` : ''} = ${num(p.total)}`;

function View({ p, s, finish, live }: ViewProps<Puzzle, number | null>) {
  const off = left(p, s) - p.total;
  const tilt = Math.max(-1, Math.min(1, (off / Math.max(Math.abs(p.total), Math.abs(left(p, s)), 1)) * 2)) * -12;
  // The pans hang straight down from the ends of the beam, whatever its tilt.
  const a = (tilt * Math.PI) / 180, end = (d: number) => ({ transform: `translate(${320 + d * 200 * Math.cos(a)}px, ${110 + d * 200 * Math.sin(a)}px)` });
  const before = p.times === 1 ? '' : `${p.times} ×`, after = p.plus > 0 ? `+ ${p.plus}` : p.plus < 0 ? `− ${-p.plus}` : '';
  const text = { 'font-size': 32, 'font-weight': 700, fill: 'var(--text)', 'dominant-baseline': 'central' } as const;
  return (
    <>
      <div class="board fill" style={{ flex: '1 1 0', minHeight: 0 }}>
        <Svg w={640} h={300} data-drop="box" label={equation(p)}>
          <rect width={640} height={300} fill="transparent" />
          <path d="M320 110 L275 292 L365 292 Z" fill="#3a4a66" />
          <rect class="beam" x={120} y={103} width={400} height={14} rx={7} fill="#8fb8ff" style={{ transformOrigin: '320px 110px', transform: `rotate(${tilt}deg)` }} />
          <circle cx={320} cy={110} r={10} fill="#ffc857" />
          {[-1, 1].map((d) => (
            <g key={d} class="beam" style={end(d)}>
              <path d="M0 0 L-105 90 M0 0 L105 90" stroke="#b0bec5" stroke-width={2} />
              <rect x={-110} y={90} width={220} height={12} rx={6} fill="#5a6d8f" />
              {d > 0 ? <text x={0} y={62} text-anchor="middle" {...text}>{num(p.total)}</text> : (
                <>
                  <text x={-34} y={62} text-anchor="end" {...text}>{before}</text>
                  <rect x={-27} y={34} width={54} height={54} rx={10} fill={s === null ? 'transparent' : '#ffc857'} stroke="#ffc857" stroke-width={3} />
                  <text x={0} y={62} text-anchor="middle" {...text} fill="#1b2333">{s === null ? '' : num(s)}</text>
                  <text x={34} y={62} {...text}>{after}</text>
                </>
              )}
            </g>
          ))}
        </Svg>
      </div>
      <div class="tray">{p.tray.map((v) => <Drag key={v} disabled={!live} onDrop={() => finish(v)} onTap={() => finish(v)}><span class="weight">{num(v)}</span></Drag>)}</div>
    </>
  );
}

/** The weight and what lies beside it, together up to 10 in JK, 12 in SK and 20 in grade 1. */
const SMALL = [10, 12, 20].map((max) => Array.from({ length: 100 }, (_, i): [number, number] => [1 + (i % 10), 1 + Math.floor(i / 10)]).filter(([a, b]) => a + b <= max));

/** Put the weight on the scale that makes both sides equal. */
export default game<Puzzle, number | null>({
  make(r, g) {
    const n = g.n;
    const [times, answer, plus] =
      n <= 1 ? [1, ...r.deal(SMALL[n + 1])]
      : n <= 3 ? (n === 3 && r.bool() ? [r.int(2, 5), r.int(1, 10), 0] : [1, r.int(1, 50), r.int(1, 50)])
      : n <= 6 ? [r.int(2, 10), r.int(1, 12), r.int(0, 30)]
      : [r.int(2, 12), r.until(() => r.int(-10, 15), (x) => x !== 0), r.int(-30, 30)];
    const tray = new Set([answer]);
    while (tray.size < (n <= 1 ? 4 : 5)) {
      const v = answer + r.int(-5, 5);
      if (n >= 7 || v >= 0) tray.add(v);
    }
    return { times, plus, total: times * answer + plus, answer, tray: r.shuffle([...tray]) };
  },
  begin: () => null,
  check: (p, s) => s === p.answer,
  solve: (p) => p.answer,
  prompt: () => 'Balance the scale!',
  say: (p) => ['Balance the scale!', equation(p)],
  answer: (p) => equation(p).replace('?', num(p.answer)),
  given: (_, s) => (s === null ? '–' : num(s)),
  tries: 2,
  help: () => 'Drag a weight into the box',
  hint: (p, s) => (left(p, s) > p.total ? 'Too heavy! One more try.' : 'Too light! One more try.'),
  again: () => null,
  View,
});
