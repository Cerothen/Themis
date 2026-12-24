import type { Rng } from '../../kit/rng';
import { game, type ViewProps } from '../../kit/game';
import { Drag } from '../../kit/ui';

/** Canadian money in cents. For making change there is a price and what was paid. */
interface Puzzle { target: number; money: number[]; price?: number; paid?: number; most?: number; /** What is paid for. */ thing?: string; /** Which coins to put in, and how many of each. */ coins?: [number, number][] }

/** What costs up to a dollar, up to three, up to a hundred, and more. */
const SHOP: [number, string[]][] = [
  [100, ['an apple 🍎', 'a banana 🍌', 'a cookie 🍪', 'a pencil ✏️', 'a balloon 🎈', 'a candy 🍬', 'a sticker ⭐', 'a carrot 🥕', 'a lollipop 🍭', 'an egg 🥚', 'a flower 🌼', 'a marble 🔵']],
  [300, ['an ice cream 🍦', 'a donut 🍩', 'a juice 🍹', 'a hot dog 🌭', 'a card 💌', 'a muffin 🍰', 'a bus ride 🚌', 'a notebook 📓', 'a bag of popcorn 🍿', 'a loaf of bread 🍞', 'a paint brush 🖌️', 'a slice of pizza 🍕']],
  [10000, ['a book 📕', 'a ball ⚽', 'a T-shirt 👕', 'a hat 🎩', 'a puzzle 🎲', 'a movie ticket 🎬', 'a lamp 💡', 'a teddy bear 🐻', 'a backpack 🎒', 'a cake 🎂', 'an umbrella ☂️', 'a plant 🌵', 'a pair of socks 👟', 'a board game 🎯', 'a kite 🎏']],
  [Infinity, ['a bicycle 🚲', 'a guitar 🎸', 'a jacket 🧥', 'a camera 📷', 'a tent ⛺', 'a watch ⌚', 'a skateboard 🏂', 'a pair of skates ⛸️', 'a drum 🥁', 'a chair 💺', 'a radio 📻', 'a train ticket 🚆']],
];
const COINS = [5, 10, 25, 100, 200], ALL = [...COINS, 500, 1000, 2000];
const MAX = 30;
const cents = (c: number) => (c < 100 ? `${c}¢` : `$${(c / 100).toFixed(2).replace('.00', '')}`);
const NAMES: Record<number, string> = { 5: 'nickel', 10: 'dime', 25: 'quarter', 100: 'loonie', 200: 'toonie' };
const named = (coins: [number, number][]) => coins.map(([v, k]) => `${k} ${NAMES[v]}${k > 1 ? 's' : ''}`).join(' and ');
const total = (s: number[]) => s.reduce((a, b) => a + b, 0);

/** The fewest pieces for an amount; taking the biggest first always works with this money. */
function fewest(amount: number, money: number[]): number[] {
  const out: number[] = [];
  for (const m of [...money].sort((a, b) => b - a)) while (amount >= m) { out.push(m); amount -= m; }
  return out;
}

function change(r: Rng, min: number, max: number, money: number[]): Puzzle {
  const price = r.int(min / 5, max / 5) * 5;
  const paid = [100, 200, 500, 1000, 2000, 5000, 10000].find((v) => v > price)!;
  return { target: paid - price, money, price, paid };
}

const LOOK: Record<number, [string, string, number]> = { 5: ['#cfd8dc', '#90a4ae', 25], 10: ['#cfd8dc', '#90a4ae', 21], 25: ['#cfd8dc', '#90a4ae', 28], 100: ['#e6b84c', '#b8860b', 30], 200: ['#e6b84c', '#cfd8dc', 32], 500: ['#6fa8dc', '#3d6fa3', 0], 1000: ['#b085d6', '#7a4fa3', 0], 2000: ['#8bd17c', '#4e8f41', 0] };

function Money({ value }: { value: number }) {
  const [fill, rim, r] = LOOK[value];
  const text = <text x="50%" y="50%" text-anchor="middle" dominant-baseline="central" font-size={r ? 17 : 22} font-weight={700} fill="#1b2333">{cents(value)}</text>;
  return r
    ? <svg class="money" viewBox="0 0 66 66" aria-label={cents(value)}><circle cx={33} cy={33} r={r - 2} fill={fill} stroke={rim} stroke-width={value === 200 ? 7 : 4} />{text}</svg>
    : <svg class="money" viewBox="0 0 116 66" aria-label={cents(value)}><rect x={3} y={6} width={110} height={54} rx={7} fill={fill} stroke={rim} stroke-width={4} />{text}</svg>;
}

function View({ p, s, set, live }: ViewProps<Puzzle, number[]>) {
  const add = (v: number) => set((old) => (old.length < MAX ? [...old, v] : old));
  return (
    <>
      <div class="vault" data-drop="vault" style={{ '--m': `${s.length <= 10 ? 52 : s.length <= 18 ? 42 : 32}px` }}>
        {s.length === 0 && 'Vault'}
        {s.map((v, i) => <button type="button" key={i} class="coin" aria-label={`Take out ${cents(v)}`} onClick={() => set((old) => old.filter((_, k) => k !== i))}><Money value={v} /></button>)}
      </div>
      <div class="tray">{p.money.map((v) => <Drag key={v} disabled={!live} label={cents(v)} onDrop={() => add(v)} onTap={() => add(v)}><Money value={v} /></Drag>)}</div>
    </>
  );
}

const upTo = (n: number) => Array.from({ length: n }, (_, i) => i + 1);
const count = (...coins: [number, number][]): Puzzle => ({ target: total(coins.map(([v, k]) => v * k)), money: COINS, coins });
/** JK, SK and grade 1: amounts of small coins, whole dollars, and coins by their names. */
const SMALL: Puzzle[][] = [
  [...upTo(10).map((k) => ({ target: k * 5, money: [5, 10] })), ...upTo(10).map((k) => ({ target: k * 100, money: [100, 200] })), ...COINS.flatMap((v) => upTo(5).map((k) => count([v, k])))],
  [...upTo(14).map((k) => ({ target: k * 5, money: [5, 10] })), ...upTo(14).map((k) => ({ target: k * 100, money: [100, 200] })), ...COINS.flatMap((v) => upTo(7).map((k) => count([v, k])))],
  [...upTo(20).map((k) => ({ target: k * 5, money: [5, 10, 25] })), ...upTo(20).map((k) => ({ target: k * 100, money: [100, 200, 500] })), ...COINS.flatMap((v, i) => COINS.slice(0, i).flatMap((w) => [[1, 2], [2, 1], [2, 3], [3, 2]].map(([a, b]) => count([v, a], [w, b]))))],
];

function make(r: Rng, n: number): Puzzle {
  if (n <= 1) return r.deal(SMALL[n + 1]);
  if (n <= 3) return n === 3 && r.bool() ? change(r, 50, 495, COINS) : { target: r.dealt(5, 60) * 5, money: COINS };
  if (n <= 6) return r.bool() ? change(r, 100, 4995, ALL) : { target: r.int(40, 2000) * 5, money: ALL };
  const target = r.int(100, 4000) * 5;
  return { target, money: ALL, most: fewest(target, ALL).length };
}

export default game<Puzzle, number[]>({
  make(r, g) {
    const p = make(r, g.n);
    if (p.coins) return p;
    const thing = r.pick(SHOP.find(([up]) => (p.price ?? p.target) <= up)![1]);
    return p.price || r.int(1, 4) > 1 ? { ...p, thing } : p;
  },
  begin: () => [],
  check: (p, s) => p.coins ? s.length === total(p.coins.map(([, k]) => k)) && p.coins.every(([v, k]) => s.filter((c) => c === v).length === k) : total(s) === p.target && (!p.most || s.length <= p.most),
  solve: (p) => (p.coins ? p.coins.flatMap(([v, k]) => upTo(k).map(() => v)) : fewest(p.target, p.money)),
  prompt: (p) => (p.coins ? `Put ${named(p.coins)} in the vault` : p.price ? `You sell ${p.thing} for ${cents(p.price)} and get ${cents(p.paid!)}. Give the change.` : p.thing ? `Pay ${cents(p.target)} for ${p.thing}${p.most ? ` with at most ${p.most} pieces` : ''}` : `Put ${cents(p.target)} in the vault${p.most ? ` with at most ${p.most} pieces` : ''}`),
  answer: (p) => p.coins ? named(p.coins) : `${cents(p.target)}: ${fewest(p.target, p.money).map(cents).join(' + ')}`,
  given: (p, s) => p.coins ? s.map(cents).join(' + ') || '–' : `${cents(total(s))} in ${s.length} ${s.length === 1 ? 'piece' : 'pieces'}`,
  ready: (_, s) => s.length > 0,
  calculator: true,
  tries: 2,
  // One kind of coin is for those who are only learning the names.
  help: (p) => `${p.coins?.length === 1 ? `A ${NAMES[p.coins[0][0]]} is ${cents(p.coins[0][0])}. ` : ''}Drag money into the vault. Tap it to take it out.`,
  hint: (p, s) => {
    if (p.coins) return `${p.coins.map(([v]) => `A ${NAMES[v]} is ${cents(v)}`).join('. ')}. One more try.`;
    const have = total(s);
    return have === p.target ? `The right amount, but use at most ${p.most} pieces.` : `${have > p.target ? 'Too much' : 'Not enough'}: that is ${cents(have)}. One more try.`;
  },
  View,
});
