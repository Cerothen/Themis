import { game, type ViewProps } from '../../kit/game';
import { pointIn, Svg, track } from '../../kit/ui';

/** Draw a field with this area, this much fence around it, or both. */
interface Puzzle { area?: number; around?: number; w: number; h: number }
type Size = [w: number, h: number];

const W = 10, H = 7, U = 50;
const fits = (p: Puzzle, [w, h]: Size) => (p.area === undefined || w * h === p.area) && (p.around === undefined || 2 * (w + h) === p.around);

function View({ p, s, set, live }: ViewProps<Puzzle, Size>) {
  const [w, h] = s, color = live ? '#ffc857' : fits(p, s) ? '#8bd17c' : '#ff8a80';
  const drag = (e: PointerEvent) => {
    if (!live) return;
    e.preventDefault();
    const svg = e.currentTarget as SVGSVGElement;
    const to = (m: PointerEvent) => { const at = pointIn(svg, m); set([Math.max(1, Math.min(W, Math.round((at.x - 45) / U))), Math.max(1, Math.min(H, Math.round((at.y - 45) / U)))]); };
    to(e);
    track(e, to, to);
  };
  const text = { fill: '#fff', 'font-size': 24, 'font-weight': 700, 'text-anchor': 'middle', 'dominant-baseline': 'central' } as const;
  return (
    <Svg w={W * U + 70} h={H * U + 70} label={`A field ${w} by ${h}`} class="fill grab" onPointerDown={drag}>
      <rect width={W * U + 70} height={H * U + 70} rx={14} fill="#1d3b2a" />
      {Array.from({ length: (W + 1) * (H + 1) }, (_, i) => <circle key={i} cx={45 + (i % (W + 1)) * U} cy={45 + Math.floor(i / (W + 1)) * U} r={3} fill="#4c7d5f" />)}
      <rect class="field" x={45} y={45} width={w * U} height={h * U} fill="#3f8a52" stroke={color} stroke-width={7} stroke-dasharray="14 5" />
      <text x={45 + (w * U) / 2} y={22} {...text}>{w}</text><text x={20} y={45 + (h * U) / 2} {...text}>{h}</text>
      <circle cx={45 + w * U} cy={45 + h * U} r={19} fill={color} stroke="#1b2333" stroke-width={3} /><text x={45 + w * U} y={46 + h * U} font-size={24} font-weight={700} text-anchor="middle" dominant-baseline="central" fill="#1b2333">⤡</text>
    </Svg>
  );
}

export default game<Puzzle, Size>({
  make(r, g) {
    const w = r.int(2, W), h = r.int(2, H), kind = g.n === 3 ? 'around' : g.n === 4 ? r.pick(['around', 'area']) : 'both';
    return { w, h, around: kind === 'area' ? undefined : 2 * (w + h), area: kind === 'around' ? undefined : w * h };
  },
  begin: () => [1, 1],
  check: fits,
  solve: (p) => [p.w, p.h],
  prompt: (p) => `Make a field with ${p.area === undefined ? `a fence of ${p.around} m around it` : p.around === undefined ? `an area of ${p.area} square metres` : `an area of ${p.area} square metres and ${p.around} m of fence`}`,
  answer: (p) => `${p.w} by ${p.h}, for example`,
  given: (_, [w, h]) => `${w} by ${h}`,
  ready: () => true,
  tries: 3,
  help: () => 'Drag the corner of the field',
  hint: (p, [w, h]) => [p.around !== undefined && `The fence is ${2 * (w + h)} m.`, p.area !== undefined && `The area is ${w * h}.`].filter(Boolean).join(' ') + ' Try again.',
  View,
});
