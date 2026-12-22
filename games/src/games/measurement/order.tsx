import { game, type ViewProps } from '../../kit/game';
import type { Rng } from '../../kit/rng';
import { type Placed, Tiles } from '../../kit/tiles';
import { COLORS, cx } from '../../kit/ui';

/** Put things in order of size: ribbons for the youngest, then measures in two units. */
interface Puzzle { things: { size: number; text?: string; color?: string }[]; up: boolean }

/** Big unit, small unit, how many small ones make a big one. */
const UNITS: [string, string, number][] = [['m', 'cm', 100], ['km', 'm', 1000], ['kg', 'g', 1000], ['L', 'mL', 1000], ['cm', 'mm', 10]];
const right = (p: Puzzle): Placed => p.things.map((_, i) => i).sort((a, b) => (p.things[a].size - p.things[b].size) * (p.up ? 1 : -1));

function View({ p, s, set, live }: ViewProps<Puzzle, Placed>) {
  const best = right(p), ribbons = !p.things[0].text;
  return <Tiles kind={cx(ribbons ? 'ribbons' : 'labels')} s={s} set={set} live={live} count={p.things.length} good={(i) => s[i] === best[i]} empty={(i) => <small>{i + 1}</small>}
    tile={(i) => { const t = p.things[i]; return t.text ? <span class="chip">{t.text}</span> : <span class="ribbon"><i style={{ width: `${t.size * 10}%`, background: t.color }} /></span>; }} />;
}

function measures(r: Rng, n: number): Puzzle['things'] {
  const [big, small, f] = r.pick(n <= 3 ? [UNITS[0], UNITS[4]] : UNITS), things: Puzzle['things'] = [];
  while (things.length < 4) {
    const whole = r.int(1, 4), size = things.length % 2 ? whole * f : r.until(() => Math.round((r.int(2, 45) / 10) * f), (v) => v % f !== 0);
    if (!things.some((t) => t.size === size)) things.push({ size, text: size % f === 0 ? `${size / f} ${big}` : n >= 5 && r.bool() ? `${size / f} ${big}` : `${size} ${small}` });
  }
  return r.mix(things);
}

export default game<Puzzle, Placed>({
  make(r, g) {
    const colors = r.shuffle(COLORS), count = g.n < 0 ? 3 : 4;
    // On young eyes: at least two tenths apart.
    const sizes = r.shuffle([2, 4, 6, 8, 10]).slice(0, count);
    return { up: g.n < 0 || r.bool(), things: g.n >= 3 ? measures(r, g.n) : sizes.map((size, i) => ({ size, color: colors[i] })) };
  },
  begin: (p) => p.things.map(() => null),
  check: (p, s) => right(p).every((t, i) => s[i] === t),
  solve: right,
  prompt: (p) => (p.things[0].text ? `Put them in order, the ${p.up ? 'smallest' : 'biggest'} first` : `Put the ribbons in order, the ${p.up ? 'shortest' : 'longest'} first`),
  answer: (p) => right(p).map((t) => p.things[t!].text ?? p.things[t!].size).join(', '),
  given: (p, s) => s.map((t) => (t === null ? '–' : p.things[t].text ?? p.things[t].size)).join(', '),
  ready: (_, s) => !s.includes(null),
  tries: 2,
  help: () => 'Drag them into place',
  hint: (p, s) => { const best = right(p), k = s.filter((t, i) => t === best[i]).length; return `${k} of ${s.length} ${k === 1 ? 'is' : 'are'} in the right place. One more try.`; },
  View,
});
