import { game, type ViewProps } from '../../kit/game';
import { groups } from '../../kit/rng';
import { Svg } from '../../kit/ui';

/** Colour a part of a cake that is cut into more slices than the fraction has parts. */
interface Puzzle { top: number; bottom: number; slices: number }

function View({ p, s, set, live }: ViewProps<Puzzle, number[]>) {
  const at = (i: number, r: number) => { const t = (i / p.slices) * 2 * Math.PI - Math.PI / 2; return `${150 + Math.cos(t) * r} ${150 + Math.sin(t) * r}`; };
  const good = s.length * p.bottom === p.top * p.slices;
  return (
    <Svg w={300} h={300} label={`A cake of ${p.slices} slices, ${s.length} coloured`}>
      <circle cx={150} cy={150} r={146} fill="#5b4636" />
      {Array.from({ length: p.slices }, (_, i) => (
        <path key={i} class="cell coin" d={`M150 150 L${at(i, 136)} A136 136 0 0 1 ${at(i + 1, 136)} Z`} stroke="#5b4636" stroke-width={5} stroke-linejoin="round"
          fill={!s.includes(i) ? '#f3e3c8' : live ? '#ff8fb1' : good ? '#8bd17c' : '#ff8a80'} onClick={() => set((old) => (old.includes(i) ? old.filter((v) => v !== i) : [...old, i]))} />
      ))}
    </Svg>
  );
}

export default game<Puzzle, number[]>({
  make(r, g) {
    const [top, bottom] = r.deal(groups(Array.from({ length: Math.min(g.fracDen + 1, 6) }, (_, i) => i + 1), 2)), most = Math.floor(12 / bottom);
    return { top, bottom, slices: bottom * r.int(g.n >= 3 ? 2 : 1, Math.min(most, g.n <= 3 ? 2 : 4)) };
  },
  begin: () => [],
  check: (p, s) => s.length * p.bottom === p.top * p.slices,
  solve: (p) => Array.from({ length: (p.top * p.slices) / p.bottom }, (_, i) => i),
  prompt: (p) => `Put icing on ${p.top}/${p.bottom} of the cake`,
  answer: (p) => `${(p.top * p.slices) / p.bottom} of ${p.slices} slices`,
  given: (p, s) => `${s.length} of ${p.slices} slices`,
  ready: (_, s) => s.length > 0,
  tries: 2,
  help: () => 'Tap slices to ice them',
  hint: (p, s) => (s.length * p.bottom > p.top * p.slices ? 'That is too much. One more try.' : 'That is not enough. One more try.'),
  View,
});
