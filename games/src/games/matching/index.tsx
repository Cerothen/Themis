import { useRef, useState } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import { haptic } from '../../kit/host';
import type { Grade } from '../../kit/grades';
import type { Rng } from '../../kit/rng';
import { cx, dropAt, pointIn, Svg, track } from '../../kit/ui';

/** Pairs that belong together; the right sides are shown in the given order. */
interface Puzzle { topic?: string; pairs: [string, string][]; order: number[] }
/** For each left side, the right side it is joined to. */
type State = (number | null)[];

const WORDS = ['zero', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten'];
const DECIMALS: [string, string][] = [['1/2', '0.5'], ['1/4', '0.25'], ['3/4', '0.75'], ['1/5', '0.2'], ['2/5', '0.4'], ['1/10', '0.1'], ['3/10', '0.3'], ['4/5', '0.8'], ['3/5', '0.6'], ['7/10', '0.7'], ['9/10', '0.9'], ['1/20', '0.05'], ['1/8', '0.125'], ['3/8', '0.375']];
const PERCENTS: [string, string][] = [['1/2', '50%'], ['1/4', '25%'], ['3/4', '75%'], ['1/5', '20%'], ['2/5', '40%'], ['1/10', '10%'], ['3/10', '30%'], ['4/5', '80%'], ['3/5', '60%'], ['9/10', '90%'], ['1/20', '5%'], ['1/100', '1%'], ['3/20', '15%']];
const ROMAN = ['I', 'II', 'III', 'IV', 'V', 'VI', 'VII', 'VIII', 'IX', 'X', 'XI', 'XII', 'XIII', 'XIV', 'XV', 'XVI', 'XVII', 'XVIII', 'XIX', 'XX'];
const ICONS = ['🍎', '⭐', '🐟', '🎈', '🌸', '🐞'];
/** Lists of pairs from other subjects, for the grades from and to. No right side fits two left sides. */
const LISTS: { from: number; to: number; ask: string; pairs: [string, string][] }[] = [
  { from: -1, to: 1, ask: 'Match each animal with its sound', pairs: [['🐶', 'woof'], ['🐱', 'meow'], ['🐮', 'moo'], ['🐷', 'oink'], ['🦆', 'quack'], ['🐑', 'baa'], ['🦁', 'roar'], ['🐸', 'ribbit'], ['🐝', 'buzz'], ['🦉', 'hoot']] },
  { from: -1, to: 1, ask: 'Match each picture with its word', pairs: [['🐟', 'fish'], ['🌞', 'sun'], ['🚌', 'bus'], ['🎩', 'hat'], ['🔑', 'key'], ['🥚', 'egg'], ['🌳', 'tree'], ['🐜', 'ant'], ['📕', 'book'], ['🔔', 'bell'], ['🥛', 'milk'], ['⭐', 'star']] },
  { from: 0, to: 3, ask: 'Match each word with its opposite', pairs: [['hot', 'cold'], ['big', 'small'], ['up', 'down'], ['day', 'night'], ['wet', 'dry'], ['fast', 'slow'], ['happy', 'sad'], ['open', 'closed'], ['full', 'empty'], ['loud', 'quiet'], ['old', 'new'], ['in', 'out'], ['left', 'right'], ['hard', 'soft']] },
  { from: 1, to: 3, ask: 'Match each animal with its young', pairs: [['dog', 'puppy'], ['cat', 'kitten'], ['cow', 'calf'], ['horse', 'foal'], ['sheep', 'lamb'], ['pig', 'piglet'], ['duck', 'duckling'], ['bear', 'cub'], ['frog', 'tadpole'], ['hen', 'chick'], ['goat', 'kid'], ['kangaroo', 'joey']] },
  { from: 2, to: 4, ask: 'Match each word with the word for more than one', pairs: [['mouse', 'mice'], ['child', 'children'], ['foot', 'feet'], ['tooth', 'teeth'], ['leaf', 'leaves'], ['goose', 'geese'], ['baby', 'babies'], ['box', 'boxes'], ['wolf', 'wolves'], ['person', 'people'], ['woman', 'women'], ['city', 'cities']] },
  { from: 3, to: 5, ask: 'Match words that mean the same', pairs: [['begin', 'start'], ['quick', 'fast'], ['large', 'big'], ['angry', 'mad'], ['smart', 'clever'], ['scared', 'afraid'], ['silent', 'quiet'], ['tired', 'sleepy'], ['gift', 'present'], ['shut', 'close'], ['repair', 'fix'], ['odd', 'strange'], ['ill', 'sick']] },
  { from: 4, to: 8, ask: 'Match each province or territory with its capital', pairs: [['Ontario', 'Toronto'], ['Alberta', 'Edmonton'], ['Manitoba', 'Winnipeg'], ['Saskatchewan', 'Regina'], ['Nova Scotia', 'Halifax'], ['B.C.', 'Victoria'], ['Yukon', 'Whitehorse'], ['Nunavut', 'Iqaluit'], ['P.E.I.', 'Charlottetown'], ['New Brunswick', 'Fredericton'], ['Newfoundland', "St. John's"]] },
  { from: 5, to: 8, ask: 'Match each country with its capital', pairs: [['Canada', 'Ottawa'], ['France', 'Paris'], ['Japan', 'Tokyo'], ['Egypt', 'Cairo'], ['Italy', 'Rome'], ['Kenya', 'Nairobi'], ['Peru', 'Lima'], ['Germany', 'Berlin'], ['Spain', 'Madrid'], ['India', 'New Delhi'], ['Brazil', 'Brasília'], ['Greece', 'Athens'], ['Norway', 'Oslo'], ['China', 'Beijing'], ['Australia', 'Canberra']] },
  { from: 4, to: 6, ask: 'Match each part of the body with its job', pairs: [['heart', 'pumps blood'], ['lungs', 'breathe'], ['stomach', 'digests food'], ['brain', 'thinks'], ['bones', 'hold you up'], ['skin', 'covers you'], ['ears', 'hear'], ['teeth', 'chew']] },
  { from: 6, to: 8, ask: 'Match each planet with what it is known for', pairs: [['Mercury', 'smallest'], ['Venus', 'hottest'], ['Earth', 'has life'], ['Mars', 'red'], ['Jupiter', 'biggest'], ['Saturn', 'bright rings'], ['Uranus', 'on its side'], ['Neptune', 'farthest out']] },
  { from: 7, to: 8, ask: 'Match each element with its symbol', pairs: [['hydrogen', 'H'], ['oxygen', 'O'], ['carbon', 'C'], ['iron', 'Fe'], ['gold', 'Au'], ['silver', 'Ag'], ['sodium', 'Na'], ['helium', 'He'], ['nitrogen', 'N'], ['copper', 'Cu'], ['lead', 'Pb'], ['calcium', 'Ca'], ['potassium', 'K'], ['chlorine', 'Cl']] },
  { from: 7, to: 8, ask: 'Match each formula with what it gives', pairs: [['length × width', 'rectangle area'], ['base × height ÷ 2', 'triangle area'], ['π × r²', 'circle area'], ['2 × π × r', 'circumference'], ['edge³', 'cube volume'], ['4 × side', 'square border'], ['distance ÷ time', 'speed'], ['mass ÷ volume', 'density']] },
];

/** Numbers that belong together. */
function numbers(r: Rng, g: Grade): [string, string] {
  if (g.n >= 5 && r.bool()) return r.pick(DECIMALS);
  if (g.mulMax > 0 && r.bool()) { const a = r.int(2, g.mulMax), b = r.int(2, g.mulMax); return r.bool() ? [`${a} × ${b}`, String(a * b)] : [`${a * b} ÷ ${b}`, String(a)]; }
  const max = Math.min(g.addMax / 2, 500), a = r.int(1, max), b = r.int(1, max);
  return g.n >= 1 && r.bool() ? [`${a + b} − ${b}`, String(a)] : [`${a} + ${b}`, String(a + b)];
}

/** What is matched, and how to draw one pair of it. */
function topic(r: Rng, g: Grade): { ask: string; draw: () => [string, string] } {
  const n = g.n, lists = LISTS.filter((l) => n >= l.from && n <= l.to);
  // Half of the time numbers, else a list of another subject.
  if (r.bool()) { const l = r.deal(lists); return { ask: l.ask, draw: () => r.pick(l.pairs) }; }
  const kinds: [boolean, string, () => [string, string]][] = [
    [n <= 0, 'Match each word with its number', () => { const k = r.int(0, 10); return [WORDS[k], String(k)]; }],
    [n <= 0, 'Count and match', () => { const k = r.int(1, 5); return [r.pick(ICONS).repeat(k), String(k)]; }],
    [n <= 1, 'Match each big letter with its small letter', () => { const c = r.pick([...'ABDEFGHJLMNQRTY']); return [c, c.toLowerCase()]; }],
    [n >= 1, 'Match each pair', () => numbers(r, g)],
    [n >= 2 && n <= 6, 'Match each Roman numeral with its number', () => { const k = r.int(1, n <= 3 ? 10 : 20); return [ROMAN[k - 1], String(k)]; }],
    [n >= 2 && n <= 4, 'Match each number with its double', () => { const k = r.int(2, 50); return [String(k), String(2 * k)]; }],
    [n >= 6, 'Match each fraction with its percent', () => r.pick(PERCENTS)],
    [n >= 7, 'Match each power with its value', () => { const [a, e] = r.pick([[2, 2], [2, 3], [2, 4], [2, 5], [3, 2], [3, 3], [5, 2], [5, 3], [6, 2], [7, 2], [8, 2], [9, 2], [10, 2], [10, 3], [4, 3], [12, 2]]); return [`${a}${'⁰¹²³⁴⁵'[e]}`, String(a ** e)]; }],
  ];
  const [, ask, draw] = r.deal(kinds.filter(([fits]) => fits));
  return { ask, draw };
}
const W = 520, ROW = 96, CARD = 190, HIGH = 80;

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  const svg = useRef<SVGGElement>(null);
  /** The left card being joined, and where the finger is. */
  const [from, setFrom] = useState<{ i: number; x: number; y: number } | null>(null);
  const y = (row: number) => row * ROW + ROW / 2;
  const join = (i: number, r: number) => { haptic('LIGHT'); set((old) => old.map((v, k) => (k === i ? r : v === r ? null : v))); setFrom(null); };
  const start = (i: number, e: PointerEvent) => {
    if (!live) return;
    e.preventDefault();
    const at = (m: PointerEvent) => pointIn(svg.current!.ownerSVGElement!, m);
    setFrom({ i, x: CARD, y: y(i) });
    let moved = false;
    track(e, (m) => { moved = true; setFrom({ i, ...at(m) }); }, (u) => {
      const place = dropAt(u);
      if (place) join(i, Number(place));
      // After a tap the card stays picked, for a tap on its partner.
      else setFrom(moved && at(u).x > CARD ? null : { i, x: CARD, y: y(i) });
    });
  };
  const card = (text: string, x: number, row: number, color: string, more: object) => (
    <g key={`${x}.${row}`} {...more}>
      <rect x={x} y={y(row) - HIGH / 2} width={CARD} height={HIGH} rx={14} fill="var(--card)" stroke={color} stroke-width={4} />
      <text x={x + CARD / 2} y={y(row)} text-anchor="middle" dominant-baseline="central" font-size={text.length > 15 ? 17 : text.length > 10 ? 21 : text.length > 8 ? 26 : 34} font-weight={700} fill="var(--text)">{text}</text>
    </g>
  );
  const color = (i: number | null) => (i === null || i < 0 ? '#46546b' : live ? '#8fb8ff' : s[i] === i ? '#8bd17c' : '#ff8a80');
  return (
    <Svg w={W} h={p.pairs.length * ROW} label="Two rows of cards">
      <g ref={svg}>
        {s.map((r, i) => r !== null && <line key={i} x1={CARD} y1={y(i)} x2={W - CARD} y2={y(p.order.indexOf(r))} stroke={color(i)} stroke-width={8} stroke-linecap="round" />)}
        {from && <line x1={CARD} y1={y(from.i)} x2={from.x} y2={from.y} stroke="#ffc857" stroke-width={8} stroke-linecap="round" pointer-events="none" />}
        {p.pairs.map(([left], i) => card(left, 0, i, from?.i === i ? '#ffc857' : s[i] !== null ? color(i) : '#46546b', { class: cx('grab'), onPointerDown: (e: PointerEvent) => start(i, e) }))}
        {p.order.map((r, row) => card(p.pairs[r][1], W - CARD, row, s.includes(r) ? color(s.indexOf(r)) : '#46546b', { 'data-drop': r, onClick: () => from && live && join(from.i, r) }))}
      </g>
    </Svg>
  );
}

export default game<Puzzle, State>({
  make(r, g) {
    const { ask, draw } = topic(r, g), pairs: [string, string][] = [];
    while (pairs.length < 4) {
      const pair = draw();
      if (!pairs.some(([a, b]) => a === pair[0] || b === pair[1])) pairs.push(pair);
    }
    return { topic: ask, pairs, order: r.mix([0, 1, 2, 3]) };
  },
  begin: (p) => p.pairs.map(() => null),
  check: (_, s) => s.every((r, i) => r === i),
  solve: (p) => p.pairs.map((_, i) => i),
  prompt: (p) => p.topic ?? 'Match each pair',
  answer: (p) => p.pairs.map(([a, b]) => `${a} = ${b}`).join('; '),
  given: (p, s) => p.pairs.map(([a], i) => `${a} = ${s[i] === null ? '–' : p.pairs[s[i]!][1]}`).join('; '),
  ready: (_, s) => s.every((r) => r !== null),
  tries: 2,
  help: () => 'Draw a line from each card to its partner',
  hint: (_, s) => { const k = s.filter((r, i) => r === i).length; return `${k} of ${s.length} ${k === 1 ? 'is' : 'are'} right. One more try.`; },
  View,
});
