import { game, type ViewProps } from '../../kit/game';
import { groups } from '../../kit/rng';
import { Drag, Svg } from '../../kit/ui';

/** Which of two plates has more, or fewer. */
interface Puzzle { icon: string; name: string; plates: [number, number]; more: boolean }

const SPOTS: [number, number][] = [[100, 100], [62, 70], [138, 130], [138, 70], [62, 130], [100, 50], [100, 150], [45, 100], [155, 100], [100, 100]];

function View({ p, s, finish, live }: ViewProps<Puzzle, number | null>) {
  const right = (i: number) => (p.plates[i] > p.plates[1 - i]) === p.more;
  return (
    <>
      <div class="pair plates">
        {p.plates.map((n, i) => (
          <Svg key={i} w={200} h={200} data-drop={i} label={`${n} ${p.name}`} onClick={() => { if (live) finish(i); }}>
            <circle cx={100} cy={100} r={94} fill="#dfe7f2" stroke={live ? '#8fb8ff' : right(i) ? '#8bd17c' : s === i ? '#ff8a80' : '#8fb8ff'} stroke-width={8} /><circle cx={100} cy={100} r={74} fill="#f6f9fd" />
            {/* Nine fit round the middle; the tenth has a place of its own. */}
            {Array.from({ length: n }, (_, k) => { const [x, y] = k === 9 ? [68, 100] : k === 0 && n === 10 ? [132, 100] : SPOTS[k]; return <text key={k} class={`pop in${k}`} style={{ transformOrigin: `${x}px ${y}px` }} x={x} y={y} font-size={n > 6 ? 30 : 36} text-anchor="middle" dominant-baseline="central">{p.icon}</text>; })}
          </Svg>
        ))}
      </div>
      <div class="supply"><Drag disabled={!live} label="Crocodile" onDrop={(d) => finish(Number(d))}><span class="croc">🐊</span></Drag></div>
    </>
  );
}

export default game<Puzzle, number | null>({
  make(r, g) {
    const max = g.n < 0 ? 5 : 10;
    const [icon, name] = r.deal([['🍪', 'cookies'], ['🍎', 'apples'], ['🍓', 'strawberries'], ['🍌', 'bananas'], ['🐟', 'fish'], ['🍊', 'oranges'], ['🥕', 'carrots'], ['🍩', 'donuts'], ['🌰', 'nuts'], ['🍒', 'cherries'], ['🥚', 'eggs'], ['🧀', 'pieces of cheese'], ['🍬', 'candies']]);
    const [a, b] = r.shuffle(r.deal(groups(Array.from({ length: max }, (_, i) => i + 1), 2)));
    return { icon, name, plates: [a, b], more: g.n < 0 || r.int(1, 3) > 1 };
  },
  begin: () => null,
  check: (p, s) => s !== null && (p.plates[s] > p.plates[1 - s]) === p.more,
  solve: (p) => ((p.plates[0] > p.plates[1]) === p.more ? 0 : 1),
  prompt: (p) => `Which plate has ${p.more ? 'more' : 'fewer'} ${p.name}?`,
  answer: (p) => `${p.more ? Math.max(...p.plates) : Math.min(...p.plates)} ${p.name}`,
  given: (p, s) => (s === null ? '–' : `${p.plates[s]} ${p.name}`),
  help: () => 'Take the crocodile to that plate, or tap the plate',
  View,
});
