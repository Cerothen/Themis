import { Svg } from './ui';

/**
 * A picture beside a question: a named shape; a rectangle a by b, a triangle with base a and
 * height b or a box a by b by c, with their measurements; or a ruler from 0 with a bar of a cm.
 */
export interface FigureSpec { shape: string; a?: number; b?: number; c?: number }

const FILL = { fill: '#3a5a8c', stroke: '#8fb8ff', 'stroke-width': 4, 'stroke-linejoin': 'round' } as const;
const LABEL = { fill: '#ffc857', 'font-size': 20, 'font-weight': 700, 'text-anchor': 'middle', 'dominant-baseline': 'central' } as const;
const SIDES: Record<string, number> = { triangle: 3, square: 4, pentagon: 5, hexagon: 6, heptagon: 7, octagon: 8, decagon: 10 };

export function Figure({ f }: { f: FigureSpec }) {
  const { shape, a = 1, b = 1, c = 1 } = f;
  const cx = 200, cy = 130, r = 105;
  if (shape === 'ruler') return <Ruler length={a} />;
  if (shape === 'circle') return <Svg w={400} h={260} label="circle"><circle cx={cx} cy={cy} r={r} {...FILL} /></Svg>;
  if (SIDES[shape]) {
    const n = SIDES[shape];
    const points = Array.from({ length: n }, (_, i) => {
      const t = -Math.PI / 2 + (i * 2 * Math.PI) / n + (n % 4 === 0 ? Math.PI / n : 0);
      return `${cx + Math.cos(t) * r},${cy + Math.sin(t) * r}`;
    }).join(' ');
    return <Svg w={400} h={260} label={shape}><polygon points={points} {...FILL} /></Svg>;
  }
  if (shape === 'rectangle') return <Svg w={400} h={260} label={shape}><rect x={50} y={60} width={300} height={140} {...FILL} /></Svg>;
  if (shape === 'rect') {
    const k = Math.min(300 / a, 180 / b), w = a * k, h = b * k, x = cx - w / 2 + 10, y = cy - h / 2 + 12;
    return <Svg w={400} h={260} label={`rectangle ${a} by ${b}`}><rect x={x} y={y} width={w} height={h} {...FILL} /><text x={x + w / 2} y={y - 18} {...LABEL}>{a}</text><text x={x - 22} y={y + h / 2} {...LABEL}>{b}</text></Svg>;
  }
  if (shape === 'tri') {
    const k = Math.min(300 / a, 180 / b), w = a * k, h = b * k, x = cx - w / 2, y = cy + h / 2 - 10, top = x + w * 0.35;
    return (
      <Svg w={400} h={260} label={`triangle, base ${a}, height ${b}`}>
        <polygon points={`${x},${y} ${x + w},${y} ${top},${y - h}`} {...FILL} />
        <line x1={top} y1={y - h} x2={top} y2={y} stroke="#ffc857" stroke-width={2} stroke-dasharray="6 5" />
        <text x={cx} y={y + 20} {...LABEL}>base {a}</text><text x={x - 8 + w * 0.12} y={y - h / 2 - 14} {...LABEL} text-anchor="end">height {b}</text>
      </Svg>
    );
  }
  const k = Math.min(210 / a, 150 / b, 330 / (a + c * 0.45)), w = a * k, h = b * k, d = c * k * 0.45;
  const x = cx - (w + d) / 2, y = cy - (h - d) / 2;
  return (
    <Svg w={400} h={280} label={`box ${a} by ${b} by ${c}`}>
      <polygon points={`${x},${y} ${x + w},${y} ${x + w + d},${y - d} ${x + d},${y - d}`} {...FILL} fill="#4a6fa5" />
      <polygon points={`${x + w},${y} ${x + w},${y + h} ${x + w + d},${y + h - d} ${x + w + d},${y - d}`} {...FILL} fill="#2e4a75" />
      <rect x={x} y={y} width={w} height={h} {...FILL} />
      <text x={x + w / 2} y={y + h + 20} {...LABEL}>{a}</text><text x={x - 18} y={y + h / 2} {...LABEL}>{b}</text><text x={x + w + d / 2 + 18} y={y + h - d / 2 + 10} {...LABEL}>{c}</text>
    </Svg>
  );
}

function Ruler({ length }: { length: number }) {
  const total = Math.max(length + 2, 10), step = 460 / total;
  return (
    <Svg w={500} h={170} label="A bar above a ruler">
      <rect x={20} y={30} width={length * step} height={26} rx={4} fill="#ffc857" />
      <rect x={8} y={62} width={484} height={74} rx={6} fill="#e8d9a8" />
      {Array.from({ length: total + 1 }, (_, i) => (
        <g key={i}><line x1={20 + i * step} x2={20 + i * step} y1={62} y2={90} stroke="#3a2f1a" stroke-width={2} /><text x={20 + i * step} y={110} font-size={18} text-anchor="middle" fill="#3a2f1a">{i}</text></g>
      ))}
    </Svg>
  );
}

/** One or two fractions as cakes cut in equal parts. */
export function Pies({ pies }: { pies: [number, number][] }) {
  return (
    <div class="pies">
      <Svg w={200 * pies.length} h={180} label={pies.map(([n, d]) => `${n} of ${d} parts`).join(' and ')}>
        {pies.map(([n, d], k) => Array.from({ length: d }, (_, i) => {
          const at = (j: number) => { const t = (j * 2 * Math.PI) / d - Math.PI / 2; return `${100 + k * 200 + Math.cos(t) * 80},${90 + Math.sin(t) * 80}`; };
          return <path key={`${k}.${i}`} d={`M${100 + k * 200},90 L${at(i)} A80,80 0 ${d === 1 ? 1 : 0} 1 ${at(i + 1)} Z`} {...FILL} fill={i < n ? '#ffc857' : '#042926'} />;
        }))}
      </Svg>
    </div>
  );
}
