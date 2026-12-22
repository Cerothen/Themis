import type { ComponentChildren } from 'preact';
import { cx, Drag } from './ui';

/** For each hole, the tile in it. */
export type Placed = (number | null)[];

/**
 * A row of holes and the tiles to drag into them. A tap puts a tile in the first free hole, or takes
 * it out again; a tile dropped on another one changes places with it.
 */
export function Tiles({ s, set, live, count, tile, empty, before, after, good, kind }: {
  s: Placed;
  set: (next: (old: Placed) => Placed) => void;
  live: boolean;
  /** How many tiles there are. */
  count: number;
  tile: (i: number) => ComponentChildren;
  /** What an empty hole shows. */
  empty?: (hole: number) => ComponentChildren;
  before?: (hole: number) => ComponentChildren;
  after?: ComponentChildren;
  /** Whether a hole holds the right tile, shown at the end. */
  good?: (hole: number) => boolean;
  kind?: string;
}) {
  const put = (t: number, hole: number) => set((old) => { const from = old.indexOf(t); return old.map((v, i) => (i === hole ? t : i === from ? old[hole] : v)); });
  return (
    <div class={cx('tiles', kind)}>
      <div class="holes">
        {s.map((t, i) => (
          <>
            {before?.(i)}
            <div key={i} class={cx('hole', t !== null && 'full', !live && good && (good(i) ? 'right' : 'wrong'))} data-drop={i}>
              {empty?.(i)}
              {t !== null && <Drag key={t} disabled={!live} onDrop={(d) => put(t, Number(d))} onTap={() => set((old) => old.map((v) => (v === t ? null : v)))}>{tile(t)}</Drag>}
            </div>
          </>
        ))}
        {after}
      </div>
      <div class="supply">
        {Array.from({ length: count }, (_, i) => s.includes(i) ? <span key={i} class="taken">{tile(i)}</span> : (
          <Drag key={i} disabled={!live} kind={`in${i}`} onDrop={(d) => put(i, Number(d))} onTap={() => { const free = s.indexOf(null); if (free >= 0) put(i, free); }}>{tile(i)}</Drag>
        ))}
      </div>
    </div>
  );
}
