import { useState } from 'preact/hooks';
import { haptic } from './host';
import { Svg } from './ui';

/** Things in rows of five: a and b beside each other to add, or a of them to take b away from. */
export interface ThingsSpec { icon: string; a: number; b: number; op: '+' | '−' }

/** A tap counts a thing, or takes it away. It only helps to think: the answer is given elsewhere. */
export function Things({ icon, a, b, op }: ThingsSpec) {
  const [tapped, setTapped] = useState<number[]>([]);
  const groups = op === '+' ? [a, b].filter((n) => n > 0) : [a];
  const wide = (n: number) => Math.min(n, 5), rows = Math.max(...groups.map((n) => Math.ceil(n / 5)));
  const w = groups.reduce((t, n) => t + wide(n) * 60, 0) + (groups.length - 1) * 60;
  let first = 0, left = 0;
  return (
    <Svg w={Math.max(w, 200)} h={rows * 64 + 8} label={groups.map((n) => `${n} ${icon}`).join(' and ')}>
      <g transform={`translate(${Math.max(0, (200 - w) / 2)} 4)`}>
        {groups.map((n, k) => {
          const x0 = left, i0 = first;
          left += wide(n) * 60 + 60;
          first += n;
          return (
            <g key={k}>
              {k > 0 && <text x={x0 - 30} y={rows * 32} text-anchor="middle" dominant-baseline="central" font-size={40} font-weight={700} fill="var(--gold)">+</text>}
              {Array.from({ length: n }, (_, i) => {
                const id = i0 + i, at = tapped.indexOf(id), x = x0 + (i % 5) * 60 + 30, y = Math.floor(i / 5) * 64 + 32;
                return (
                  <g key={i} class="thing" onClick={() => { haptic('LIGHT'); setTapped((old) => (at >= 0 ? old.filter((t) => t !== id) : [...old, id])); }}>
                    <rect x={x - 30} y={y - 32} width={60} height={64} fill="transparent" />
                    <text class={at < 0 ? '' : op === '−' ? 'gone' : 'counted'} style={{ transformOrigin: `${x}px ${y}px` }} x={x} y={y} text-anchor="middle" dominant-baseline="central" font-size={44}>{icon}</text>
                    {at >= 0 && op === '+' && <><circle cx={x + 18} cy={y + 18} r={13} fill="var(--gold)" /><text x={x + 18} y={y + 19} text-anchor="middle" dominant-baseline="central" font-size={17} font-weight={700} fill="#1b2333">{at + 1}</text></>}
                    {at >= 0 && op === '−' && <path d={`M${x - 16} ${y - 16} l32 32 m0 -32 l-32 32`} stroke="var(--bad)" stroke-width={5} stroke-linecap="round" />}
                  </g>
                );
              })}
            </g>
          );
        })}
      </g>
    </Svg>
  );
}
