import { useRef } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import type { Rng } from '../../kit/rng';
import { COLORS, pointIn, Split, Stepper, Svg, track } from '../../kit/ui';

/** Heights go in steps from 0 to max. Of a mean or a median only the last bar can be moved. */
interface Puzzle { goal: 'match' | 'mean' | 'median'; topic: string; items: [icon: string, name: string][]; values: number[]; step: number; max: number; wanted: number; pictures: boolean }

const TOPICS: [string, [string, string][]][] = [
  ['Favourite fruit', [['🍎', 'Apples'], ['🍌', 'Bananas'], ['🍇', 'Grapes'], ['🍊', 'Oranges'], ['🍓', 'Berries']]],
  ['Class pets', [['🐶', 'Dogs'], ['🐱', 'Cats'], ['🐟', 'Fish'], ['🐰', 'Rabbits'], ['🐦', 'Birds']]],
  ['Weather this month', [['☀️', 'Sunny'], ['🌧️', 'Rainy'], ['☁️', 'Cloudy'], ['❄️', 'Snowy'], ['🌬️', 'Windy']]],
  ['Favourite sport', [['⚽', 'Soccer'], ['🏒', 'Hockey'], ['🏀', 'Basketball'], ['⚾', 'Baseball'], ['🏊', 'Swimming']]],
  ['How we get to school', [['🚌', 'Bus'], ['🚗', 'Car'], ['🚲', 'Bike'], ['🚶', 'Walk'], ['🛴', 'Scooter']]],
  ['Instruments we play', [['🎸', 'Guitar'], ['🎹', 'Piano'], ['🥁', 'Drums'], ['🎻', 'Violin'], ['🎺', 'Trumpet']]],
  ['Books we borrowed', [['🚀', 'Space'], ['🐉', 'Dragons'], ['🐴', 'Horses'], ['🔬', 'Science'], ['🏰', 'Castles']]],
  ['Birds we saw', [['🦆', 'Ducks'], ['🦉', 'Owls'], ['🐦', 'Jays'], ['🦅', 'Hawks'], ['🦃', 'Turkeys']]],
  ['Lunches sold', [['🍕', 'Pizza'], ['🌭', 'Hot dogs'], ['🍲', 'Soup'], ['🍔', 'Burgers'], ['🌮', 'Tacos']]],
  ['Trash from the beach', [['🥄', 'Spoons'], ['🍾', 'Bottles'], ['📰', 'Paper'], ['🎈', 'Balloons'], ['👟', 'Shoes']]],
  ['Vegetables we grew', [['🥕', 'Carrots'], ['🌽', 'Corn'], ['🥔', 'Potatoes'], ['🥒', 'Cukes'], ['🍅', 'Tomatoes']]],
  ['Pets at the vet', [['🐢', 'Turtles'], ['🐹', 'Hamsters'], ['🐍', 'Snakes'], ['🐴', 'Horses'], ['🐱', 'Cats']]],
  ['Bugs we counted', [['🐜', 'Ants'], ['🐝', 'Bees'], ['🐞', 'Ladybugs'], ['🦋', 'Butterflies'], ['🐌', 'Snails']]],
  ['Rocks collected', [['⚪', 'White'], ['⚫', 'Black'], ['🔴', 'Red'], ['🔵', 'Blue'], ['💎', 'Crystals']]],
];
const free = (p: Puzzle, i: number) => p.goal === 'match' || i === p.values.length - 1;
const sum = (v: number[]) => v.reduce((a, b) => a + b, 0);

function View({ p, s, set, live }: ViewProps<Puzzle, number[]>) {
  const g = useRef<SVGGElement>(null), n = s.length, last = n - 1, H = 300, W = 60 + n * 90, y = (v: number) => 20 + H * (1 - v / p.max);
  const put = (i: number, v: number) => set((old) => old.map((h, k) => (k === i ? v : h)));
  const down = (i: number) => (e: PointerEvent) => {
    if (!live) return;
    e.preventDefault();
    const to = (ev: PointerEvent) => put(i, Math.max(0, Math.min(p.max, Math.round(((20 + H - pointIn(g.current!.ownerSVGElement!, ev).y) / H) * (p.max / p.step)) * p.step)));
    to(e);
    track(e, to, () => {});
  };
  const every = p.max / p.step > 10 ? p.max / 10 : p.step;
  return (
    <Split board={
      <Svg w={W} h={H + 80} label="A bar graph" style={{ touchAction: 'none' }}>
        <g ref={g}>
          {Array.from({ length: Math.round(p.max / every) + 1 }, (_, i) => <g key={i}><line x1={50} x2={W} y1={y(i * every)} y2={y(i * every)} stroke="var(--line)" stroke-width={1} /><text x={42} y={y(i * every)} text-anchor="end" dominant-baseline="central" font-size={17} fill="var(--dim)">{i * every}</text></g>)}
          {s.map((h, i) => {
            const x = 60 + i * 90, mine = free(p, i), wrong = !live && h !== p.values[i];
            return (
              <g key={i}>
                <rect x={x + 8} y={y(h)} width={64} height={y(0) - y(h)} rx={6} fill={wrong ? '#ff8a80' : COLORS[i]} opacity={mine ? 1 : 0.55} />
                {(p.goal !== 'match' || !live) && <text x={x + 40} y={y(h) - 8} text-anchor="middle" font-size={18} font-weight={700} fill="var(--text)">{h}</text>}
                {mine && live && <g><rect x={x + 4} y={y(h) - 5} width={72} height={10} rx={5} fill="#eef2f7" /><rect x={x} y={0} width={80} height={H + 30} fill="transparent" onPointerDown={down(i)} style={{ cursor: 'ns-resize' }} /></g>}
                <text x={x + 40} y={H + 46} text-anchor="middle" font-size={28}>{p.items[i][0]}</text><text x={x + 40} y={H + 74} text-anchor="middle" font-size={16} fill="var(--dim)">{p.items[i][1]}</text>
              </g>
            );
          })}
        </g>
      </Svg>
    }>
      {p.goal === 'match'
        ? <table class="table"><tbody>{p.items.map(([icon, name], i) => <tr key={name}><td>{name}</td><td>{p.pictures ? icon.repeat(p.values[i]) : p.values[i]}</td></tr>)}</tbody></table>
        : <Stepper name={p.items[last][1]} text={`${p.items[last][1]}: ${s[last]}`} value={s[last]} min={0} max={p.max} step={p.step} leap={5 * p.step} disabled={!live} onChange={(v) => put(last, v)} />}
    </Split>
  );
}

function make(r: Rng, n: number): Puzzle {
  const [topic, all] = r.deal(TOPICS), items = (k: number) => r.shuffle(all).slice(0, k), value = (max: number, step: number) => step * r.int(1, max / step);
  const match = (k: number, step: number, max: number): Puzzle => ({ goal: 'match', topic, items: items(k), values: Array.from({ length: k }, () => value(max, step)), step, max, wanted: 0, pictures: n <= 0 });
  const mean = (k: number, step: number, max: number): Puzzle => {
    const values = r.until(() => Array.from({ length: k }, () => value(max, step)), (v) => sum(v) % k === 0);
    return { goal: 'mean', topic, items: items(k), values, step, max, wanted: sum(values) / k, pictures: false };
  };
  // Two bars below the median and two above, so that only one height is right.
  const median = (max: number): Puzzle => { const v = r.int(3, max - 2); return { goal: 'median', topic, items: items(5), values: [...r.shuffle([r.int(1, v - 1), r.int(1, v - 1), r.int(v + 1, max), r.int(v + 1, max)]), v], step: 1, max, wanted: v, pictures: false }; };
  if (n <= 1) return match(n < 0 ? 2 : 3, 1, n <= 0 ? 5 : 10);
  if (n <= 4) return match(4, [1, 2, 5][n - 2], [10, 20, 50][n - 2]);
  if (n === 5) return r.bool() ? match(5, 10, 100) : mean(4, 1, 20);
  return n === 6 ? mean(5, 2, 30) : r.bool() ? mean(5, 1, 40) : median(40);
}

/** Drag the bars of a graph to match a table, or so that the mean or median comes out right. */
export default game<Puzzle, number[]>({
  make: (r, g) => make(r, g.n),
  begin: (p) => p.values.map((v, i) => (free(p, i) ? 0 : v)),
  check: (p, s) => String(s) === String(p.values),
  solve: (p) => p.values,
  prompt: (p) => (p.goal === 'match' ? `Make the graph match the table: ${p.topic}` : `${p.topic}: set the last bar so that the ${p.goal} is ${p.wanted}`),
  answer: (p) => p.items.map(([, name], i) => (free(p, i) ? `${name} ${p.values[i]}` : '')).filter(Boolean).join(', '),
  given: (p, s) => p.items.map(([, name], i) => (free(p, i) ? `${name} ${s[i]}` : '')).filter(Boolean).join(', '),
  ready: (p, s) => s.every((h, i) => h > 0 || !free(p, i)),
  calculator: true,
  place: (p) => (p.goal === 'match' ? undefined : (s, v) => (v >= 0 && v <= p.max && v % p.step === 0 ? [...s.slice(0, -1), v] : null)),
  tries: 2,
  help: (p) => (p.goal === 'match' ? 'Drag each bar to its height' : 'Drag the last bar, or use the buttons'),
  hint(p, s) {
    if (p.goal === 'match') { const k = s.filter((h, i) => h === p.values[i]).length; return `${k} of ${s.length} bars ${k === 1 ? 'is' : 'are'} right. One more try.`; }
    return `The ${p.goal} is now ${p.goal === 'mean' ? Math.round((sum(s) / s.length) * 100) / 100 : [...s].sort((a, b) => a - b)[2]}. One more try.`;
  },
  View,
});
