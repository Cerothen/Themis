import type { ComponentChildren } from 'preact';
import { num } from './quiz';
import { Svg } from './ui';

/** The points of a grid with an x and a y axis, both from min to max. Children get the drawing's places for x and y. */
export function Points({ min, max, onTap, children, numbers = true }: { min: number; max: number; onTap: (x: number, y: number) => void; children: (X: (x: number) => number, Y: (y: number) => number) => ComponentChildren; numbers?: boolean }) {
  const u = 60, n = max - min + 1, w = (n - 1) * u + 100;
  const X = (x: number) => (x - min) * u + 55, Y = (y: number) => (max - y) * u + 40;
  const all = Array.from({ length: n }, (_, i) => i + min), text = { fill: 'var(--dim)', 'font-size': 20, 'text-anchor': 'middle', 'dominant-baseline': 'central' } as const;
  return (
    <Svg w={w} h={w} label="A grid with an x and a y axis">
      <rect width={w} height={w} rx={12} fill="#1d3b2a" />
      {all.map((v) => {
        const axis = numbers && v === 0, stroke = { stroke: axis ? '#eef2f7' : '#4c7d5f', 'stroke-width': axis ? 4 : 2 };
        return (
          <g key={v}>
            <line x1={X(v)} x2={X(v)} y1={Y(max)} y2={Y(min)} {...stroke} />
            <line y1={Y(v)} y2={Y(v)} x1={X(min)} x2={X(max)} {...stroke} />
            {numbers && <text x={X(v) + (min < 0 && v === 0 ? 14 : 0)} y={Y(0) + 20} {...text}>{num(v)}</text>}
            {numbers && v !== 0 && <text x={X(0) - 22} y={Y(v)} {...text}>{num(v)}</text>}
          </g>
        );
      })}
      <g pointer-events="none">{children(X, Y)}</g>
      {all.flatMap((x) => all.map((y) => <circle key={`${x}.${y}`} cx={X(x)} cy={Y(y)} r={u / 2} fill="transparent" onClick={() => onTap(x, y)} />))}
    </Svg>
  );
}
