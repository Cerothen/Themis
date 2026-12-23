import type { Grade } from '../../kit/grades';
import { number, quiz, type Quiz } from '../../kit/quiz';
import type { Rng } from '../../kit/rng';
import { NAMES } from '../../kit/people';
import { ops, sum, type Op } from '../../kit/sums';

const THINGS = ['apples', 'stickers', 'marbles', 'books', 'cookies', 'shells', 'pencils', 'cards', 'blocks', 'stamps', 'buttons', 'beads', 'crayons', 'muffins', 'balloons', 'coins', 'acorns', 'tickets', 'seeds', 'photos', 'ribbons', 'magnets', 'peaches', 'badges', 'feathers', 'postcards', 'erasers', 'candles', 'puzzles', 'comics', 'pinecones', 'keychains', 'plums', 'pretzels', 'dominoes', 'bookmarks', 'tulips', 'chestnuts', 'toy cars', 'paper planes'];
/** Things the youngest can see and count. */
const PICTURES: Record<string, string> = { apples: '🍎', cookies: '🍪', books: '📕', shells: '🐚', flowers: '🌸', balloons: '🎈', cars: '🚗', stars: '⭐', bananas: '🍌', fish: '🐟', strawberries: '🍓', ladybugs: '🐞', frogs: '🐸', carrots: '🥕', gifts: '🎁', oranges: '🍊' };

/** Who and what a story is about, and its two numbers. */
interface Cast { name: string; friend: string; thing: string; a: number; b: number }
type Story = (c: Cast) => string;

const STORIES: Record<Op, Story[]> = {
  '+': [
    ({ name, friend, thing, a, b }) => `${name} has ${a} ${thing}. ${friend} gives ${name} ${b} more. How many ${thing} does ${name} have now?`,
    ({ name, friend, thing, a, b }) => `${name} has ${a} ${thing} and ${friend} has ${b}. How many ${thing} do they have together?`,
    ({ name, thing, a, b }) => `${name} finds ${a} ${thing} in the morning and ${b} in the afternoon. How many ${thing} is that in all?`,
    ({ name, friend, thing, a, b }) => `${friend} has ${a} ${thing}. ${name} has ${b} more than ${friend}. How many ${thing} does ${name} have?`,
    ({ name, thing, a, b }) => `${name} gives away ${a} ${thing} and has ${b} left. How many ${thing} were there at first?`,
    ({ thing, a, b }) => `There are ${a} ${thing} in one box and ${b} in another. How many ${thing} are in both boxes?`,
    ({ name, thing, a, b }) => `${name} wants to make ${a} ${thing} today and ${b} tomorrow. How many ${thing} will that be?`,
    ({ a, b }) => `${a} birds sit in a tree and ${b} more land on it. How many birds are in the tree?`,
    ({ name, a, b }) => `${name} reads ${a} pages on Monday and ${b} on Tuesday. How many pages is that?`,
    ({ a, b }) => `A camp has ${a} girls and ${b} boys. How many children are at the camp?`,
    ({ a, b }) => `A tree is ${a} years old. How many years old will it be in ${b} years?`,
    ({ name, friend, a, b }) => `${name} scores ${a} points and ${friend} scores ${b}. How many points does their team have?`,
  ],
  '−': [
    ({ name, friend, thing, a, b }) => `${name} has ${a} ${thing} and gives ${b} to ${friend}. How many ${thing} does ${name} have left?`,
    ({ name, thing, a, b }) => `${name} had ${a} ${thing} and lost ${b}. How many ${thing} are left?`,
    ({ name, thing, a, b }) => `There are ${a} ${thing} on the table. ${name} takes ${b} away. How many ${thing} stay on the table?`,
    ({ name, friend, thing, a, b }) => `${name} has ${a} ${thing} and ${friend} has ${b}. How many more ${thing} does ${name} have than ${friend}?`,
    ({ name, thing, a, b }) => `${name} wants ${a} ${thing} and has ${b} so far. How many more ${thing} does ${name} need?`,
    ({ thing, a, b }) => `A box holds ${a} ${thing}. ${b} of them are red and the rest are blue. How many ${thing} are blue?`,
    ({ a, b }) => `${a} birds sit on a fence and ${b} fly away. How many birds are left?`,
    ({ name, a, b }) => `${name} has a book of ${a} pages and has read ${b}. How many pages are left to read?`,
    ({ a, b }) => `A train has ${a} people on it and ${b} get off. How many people are still on the train?`,
    ({ name, a, b }) => `${name} has $${a} and spends $${b}. How many dollars are left?`,
    ({ name, a, b }) => `${name} baked ${a} pies and sold ${b}. How many pies are left?`,
    ({ a, b }) => `There were ${a} ducks on a pond and ${b} swam away. How many ducks are still there?`,
  ],
  '×': [
    ({ name, thing, a, b }) => `${name} has ${a} bags with ${b} ${thing} in each bag. How many ${thing} is that altogether?`,
    ({ name, a, b }) => `${name} plants ${a} rows of ${b} tulips. How many tulips does ${name} plant?`,
    ({ name, a, b }) => `${name} reads ${b} pages every day. How many pages does ${name} read in ${a} days?`,
    ({ a, b }) => `One ticket costs $${b}. How many dollars do ${a} tickets cost?`,
    ({ a, b }) => `A theatre has ${a} rows with ${b} seats in each. How many seats are there?`,
    ({ name, friend, thing, a, b }) => `${friend} has ${b} ${thing}. ${name} has ${a} times as many. How many ${thing} does ${name} have?`,
    ({ a, b }) => `A van can carry ${b} people. How many people can ${a} vans carry?`,
    ({ name, a, b }) => `${name} runs ${b} laps at each practice. How many laps is that in ${a} practices?`,
    ({ a, b }) => `A spider plant grows ${b} cm every month. How many cm does it grow in ${a} months?`,
    ({ a, b }) => `One box holds ${b} eggs. How many eggs are in ${a} full boxes?`,
    ({ name, a, b }) => `${name} earns $${b} for every lawn. How many dollars are ${a} lawns worth?`,
    ({ a, b }) => `A baker makes ${a} trays of ${b} rolls. How many rolls is that?`,
    ({ a, b }) => `${a} friends each bring ${b} balloons to a party. How many balloons are there?`,
    ({ name, a, b }) => `${name} swims ${b} lengths a day. How many lengths is that after ${a} days?`,
    ({ a, b }) => `A parking lot has ${a} rows of ${b} cars. How many cars are parked there?`,
  ],
  '÷': [
    ({ name, thing, a, b }) => `${name} shares ${a} ${thing} equally among ${b} friends. How many ${thing} does each friend get?`,
    ({ name, thing, a, b }) => `${name} packs ${a} ${thing} into bags of ${b}. How many bags does ${name} fill?`,
    ({ a, b }) => `${a} students make ${b} equal teams. How many students are on each team?`,
    ({ a, b }) => `${b} tickets cost $${a}. How many dollars does one ticket cost?`,
    ({ name, a, b }) => `${name} reads a book of ${a} pages in ${b} days, the same number each day. How many pages is that a day?`,
    ({ a, b }) => `A baker puts ${a} buns on trays, ${b} on each tray. How many trays are needed?`,
    ({ a, b }) => `A rope of ${a} m is cut into ${b} equal pieces. How many metres long is each piece?`,
    ({ a, b }) => `${a} chairs stand in ${b} equal rows. How many chairs are in each row?`,
    ({ name, a, b }) => `${name} saves $${b} a week. After how many weeks does ${name} have $${a}?`,
    ({ a, b }) => `${a} eggs are packed in boxes of ${b}. How many boxes are full?`,
    ({ name, a, b }) => `${name} plants ${a} seeds in ${b} pots, the same number in each. How many seeds are in one pot?`,
    ({ a, b }) => `A machine fills ${a} bottles in ${b} minutes. How many bottles does it fill each minute?`,
    ({ a, b }) => `${a} players are split into teams of ${b}. How many teams are there?`,
    ({ a, b }) => `A farmer puts ${a} sheep in ${b} pens, the same number in each. How many sheep are in one pen?`,
  ],
};
/** Stories for numbers too big for a pocket. */
const BIG: Record<'+' | '−', Story[]> = {
  '+': [
    ({ a, b }) => `A museum had ${a} visitors in May and ${b} in June. How many visitors is that together?`,
    ({ a, b }) => `One town has ${a} people and the next has ${b}. How many people live in both towns?`,
    ({ name, a, b }) => `${name} walked ${a} steps on Saturday and ${b} on Sunday. How many steps is that in all?`,
    ({ a, b }) => `A farm sold ${a} kg of corn last year and ${b} kg this year. How many kg is that in total?`,
    ({ a, b }) => `A library has ${a} books and buys ${b} more. How many books does it have now?`,
    ({ a, b }) => `A plane flies ${a} km and then another ${b} km. How many km does it fly?`,
  ],
  '−': [
    ({ a, b }) => `A stadium has ${a} seats and ${b} are taken. How many seats are free?`,
    ({ a, b }) => `A school wants to raise $${a} and has $${b}. How many dollars are still missing?`,
    ({ a, b }) => `A truck carries ${a} kg of sand and unloads ${b} kg. How many kg are still on the truck?`,
    ({ a, b }) => `A town of ${a} people had ${b} fewer ten years ago. How many people lived there then?`,
    ({ name, a, b }) => `${name} has a goal of ${a} steps and has taken ${b}. How many steps are left?`,
    ({ a, b }) => `A trip is ${a} km long. After ${b} km the bus stops for lunch. How many km are left?`,
  ],
};

/** Stories with a formula or more than one step, from the grade they start in. */
function steps(r: Rng, g: Grade): Quiz {
  const n = g.n, [name, friend] = r.shuffle(NAMES), thing = r.pick(THINGS);
  const ask = (text: string, answer: number, more?: Partial<Quiz>) => number(text, answer, g, r, { sign: false, ...more });
  const kinds: [boolean, () => Quiz][] = [
    [n <= 5, () => { const a = r.int(2, 5), b = r.int(3, 9), c = r.int(1, a * b - 1); return ask(`${name} buys ${a} packs of ${b} ${thing} and gives ${c} to ${friend}. How many ${thing} are left?`, a * b - c); }],
    [n <= 5, () => { const a = r.int(5, 30), b = r.int(2, 20), c = r.int(2, a + b - 1); return ask(`A bus has ${a} people on it. ${b} get on and ${c} get off. How many people are on the bus now?`, a + b - c); }],
    [n <= 6, () => { const a = r.int(2, 6), p = r.int(2, 9), q = r.int(2, 9); return ask(`${name} buys ${a} sandwiches for $${p} each and a pie for $${q}. How many dollars is that?`, a * p + q); }],
    [n >= 4 && n <= 6, () => { const a = r.int(2, 6), p = r.int(3, 9), paid = a * p <= 20 ? 20 : a * p <= 50 ? 50 : 100; return ask(`${name} buys ${a} tickets at $${p} each and pays with $${paid}. How many dollars come back?`, paid - a * p); }],
    [n >= 4 && n <= 6, () => { const seats = r.int(4, 9), full = r.int(2, 8), rest = r.int(1, seats - 1); return ask(`${full * seats + rest} children go on a trip. Each van takes ${seats} children. How many vans are needed?`, full + 1); }],
    [n >= 5, () => { const mean = r.int(6, n >= 7 ? 60 : 20), d = r.int(1, 5), e = r.int(1, 5); return ask(`${name} scored ${mean - d}, ${mean + d + e} and ${mean - e} points in three games. What is the mean score?`, mean); }],
    [n >= 5, () => { const unit = r.int(2, 9), a = r.int(2, 6), b = r.int(7, 12); return ask(`${a} notebooks cost $${a * unit}. How many dollars do ${b} notebooks cost?`, b * unit); }],
    [n >= 5, () => { const speed = r.int(3, 12) * 5, h = r.int(2, 6); return ask(`${name} rides ${speed * h} km in ${h} hours at a steady speed. How many km is that each hour?`, speed); }],
    [n >= 5, () => { const [part, whole] = r.pick([[1, 2], [1, 4], [3, 4], [2, 3], [2, 5], [3, 5]]), all = whole * r.int(3, 12); return ask(`${part}/${whole} of the ${all} students in a club play chess. How many students is that?`, (all / whole) * part); }],
    [n >= 6, () => { const pct = r.pick([10, 20, 25, 50]), price = r.int(2, 15) * 20; return ask(`A $${price} jacket is ${pct}% off. How many dollars does it cost now?`, price - (price * pct) / 100); }],
    [n >= 6, () => { const a = r.int(2, 5), b = r.until(() => r.int(2, 7), (v) => v !== a), k = r.int(2, 9); return ask(`For every ${a} red beads, ${name} uses ${b} blue beads. How many blue beads go with ${a * k} red beads?`, b * k); }],
    [n >= 6, () => { const l = r.int(4, 15), w = r.int(3, 10), c = r.int(2, 9); return ask(`A floor is ${l} m by ${w} m. Carpet costs $${c} for a square metre. How many dollars is a carpet for the whole floor?`, l * w * c); }],
    [n >= 7, () => { const x = r.int(4, 20), k = r.int(2, 4); return ask(`${name} is ${k} times as old as ${friend}. Together they are ${x * (k + 1)}. How old is ${friend}?`, x); }],
    [n >= 7, () => { const x = r.int(5, 40); return ask(`Three whole numbers in a row add up to ${3 * x + 3}. What is the smallest of them?`, x); }],
    [n >= 7, () => { const fixed = r.int(3, 12), per = r.int(2, 5), km = r.int(3, 20); return ask(`A taxi costs $${fixed} plus $${per} for each km. A ride costs $${fixed + per * km}. How many km long was it?`, km); }],
    [n >= 7, () => { const low = r.int(2, 20), up = r.int(3, 30); return ask(`It is −${low} °C at night and ${up} degrees warmer by noon. How many °C is it at noon?`, up - low, { sign: true }); }],
    [n >= 7, () => { const a = r.int(3, 9), b = r.int(2, 9); return ask(`${name} has ${a} shirts and ${b} pairs of pants. How many different outfits of one shirt and one pair are there?`, a * b); }],
    [n >= 8, () => { const [a, b, c] = r.pick([[3, 4, 5], [5, 12, 13], [8, 15, 17], [6, 8, 10], [9, 12, 15], [12, 16, 20]]); return ask(`A ladder of ${c} m leans on a wall. Its foot is ${a} m from the wall. How many metres up does it reach?`, b); }],
    [n >= 8, () => { const p = r.int(2, 20) * 100, rate = r.int(2, 8), t = r.int(2, 5); return ask(`${name} saves $${p} at ${rate}% simple interest a year. How many dollars of interest is that after ${t} years?`, (p * rate * t) / 100); }],
    [n >= 8, () => { const pct = r.pick([20, 25, 30, 40, 60, 75]), all = r.int(2, 12) * 20; return ask(`${(all * pct) / 100} of ${all} students walk to school. What percent of the students is that?`, pct); }],
    [n >= 8, () => { const x = r.int(5, 30), more = r.int(2, 15); return ask(`${name} and ${friend} have $${2 * x + more} together. ${name} has $${more} more than ${friend}. How many dollars does ${friend} have?`, x); }],
  ];
  return r.deal(kinds.filter(([fits]) => fits))[1]();
}

/** One operation; from grade 3 also stories with more steps, more of them as the grade goes up. */
export default quiz((r, g) => {
  if (g.n >= 3 && r.deal(g.n >= 6 ? [true, true, false] : [true, false])) return steps(r, g);
  const op = r.deal(ops(g)), [name, friend] = r.shuffle(NAMES), thing = r.pick(g.n <= 1 ? Object.keys(PICTURES) : THINGS);
  // More than one, so that "bags", "friends" and "apples" are right.
  const [a, b, c] = r.until(() => sum(op, g, r, false), ([x, y]) => x > 1 && y > 1);
  const big = (op === '+' || op === '−') && a + b > 300;
  // To the youngest "more than" and "at first" are puzzles of their own.
  const stories = big ? BIG[op as '+' | '−'] : g.n <= 0 ? [...STORIES[op].slice(0, 3), ...STORIES[op].slice(6)] : STORIES[op];
  const things = g.n <= 1 && (op === '+' || op === '−') ? { icon: PICTURES[thing], a, b, op } as const : undefined;
  return number(r.deal(stories)({ name, friend, thing, a, b }), c, g, r, { sign: false, things });
}, { calculator: true });
