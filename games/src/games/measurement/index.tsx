import { num, number, quiz, type Quiz } from '../../kit/quiz';

const FACTS: [string, number][] = [
  ['How many days are in a week?', 7], ['How many hours are in a day?', 24], ['How many minutes are in an hour?', 60],
  ['How many months are in a year?', 12], ['How many seconds are in a minute?', 60],
];
const COINS: [string, number][] = [['nickel', 5], ['dime', 10], ['quarter', 25], ['loonie', 100], ['toonie', 200]];
/** Big unit, small unit, how many small ones make a big one. */
const UNITS: [string, string, number][] = [['m', 'cm', 100], ['km', 'm', 1000], ['kg', 'g', 1000], ['L', 'mL', 1000], ['hours', 'minutes', 60], ['minutes', 'seconds', 60], ['cm', 'mm', 10]];
/** The bigger one first. */
const COMPARE: Record<string, [string, string][]> = {
  'is longer': [['a bus', 'a pencil'], ['a snake', 'a worm'], ['a train', 'a car'], ['a bed', 'a shoe'], ['a giraffe\'s neck', 'a cat\'s tail']],
  'is heavier': [['an elephant', 'a mouse'], ['a bowling ball', 'a balloon'], ['a watermelon', 'a grape'], ['a car', 'a bicycle'], ['a dog', 'a feather']],
  'holds more': [['a bathtub', 'a cup'], ['a pool', 'a bucket'], ['a pot', 'a spoon'], ['a jug', 'a glass'], ['a bottle', 'a thimble']],
};
/** What to measure, the best unit first. */
const BEST: [string, string[]][] = [
  ['the length of a pencil', ['cm', 'm', 'km']], ['the height of a door', ['m', 'cm', 'km']], ['the distance to the next town', ['km', 'm', 'cm']],
  ['the mass of an apple', ['g', 'kg', 'L']], ['the mass of a dog', ['kg', 'g', 'mL']], ['the water in a bathtub', ['L', 'mL', 'kg']],
  ['the medicine in a spoon', ['mL', 'L', 'g']], ['the length of an ant', ['mm', 'm', 'km']], ['how long a movie lasts', ['hours', 'seconds', 'days']],
  ['how long a sneeze lasts', ['seconds', 'hours', 'minutes']],
];
const clock = (minutes: number) => `${((Math.floor(minutes / 60) + 11) % 12) + 1}:${String(minutes % 60).padStart(2, '0')}`;

export default quiz((r, g) => {
  const n = g.n;
  const ask = (text: string, answer: number, more?: Partial<Quiz>) => number(text, answer, g, r, { sign: false, ...more });
  const kinds: [boolean, () => Quiz][] = [
    [n <= 1, () => {
      const what = r.pick(Object.keys(COMPARE)), [big, small] = r.pick(COMPARE[what]), choices = r.shuffle([big, small]);
      return { text: `Which ${what}: ${choices[0]} or ${choices[1]}?`, answer: big, choices };
    }],
    [n >= 1 && n <= 3, () => {
      const [thing, units] = r.pick(BEST);
      return { text: `Which unit would you use to measure ${thing}?`, answer: units[0], choices: r.shuffle(units) };
    }],
    [n <= 2, () => { const [q, a] = r.pick(FACTS); return ask(q, a); }],
    [n >= 1, () => {
      const pool = n >= 2 ? COINS : COINS.slice(0, 3), count = r.int(2, n >= 2 ? 5 : 3);
      const mine = Array.from({ length: count }, () => r.pick(pool));
      const text = pool.map((c) => [c[0], mine.filter((m) => m === c).length] as const).filter(([, k]) => k).map(([c, k]) => `${k} ${c}${k > 1 ? 's' : ''}`).join(', ');
      return ask(`You have ${text}. How many cents is that?`, mine.reduce((t, [, v]) => t + v, 0));
    }],
    [n >= 0 && n <= 4, () => { const a = r.int(2, n <= 1 ? 10 : 15); return ask('How long is the bar in centimetres?', a, { figure: { shape: 'ruler', a } }); }],
    [n >= 2, () => {
      const start = r.int(1, 11) * 60 + r.int(0, 11) * 5, add = n >= 4 ? r.int(1, 30) * 5 : r.pick([15, 30, 45, 60]);
      return ask(`It is ${clock(start)}. How many minutes until ${clock(start + add)}?`, add);
    }],
    [n >= 2, () => {
      const start = g.negatives ? r.int(-15, 5) : r.int(0, 20), change = r.int(2, n >= 5 ? 20 : 10);
      const down = n >= 4 && r.bool() && (g.negatives || change <= start);
      return ask(`It was ${num(start)} °C and ${down ? 'cooled down' : 'warmed up'} ${change} degrees. What is the temperature now?`, start + (down ? -change : change), { sign: g.negatives });
    }],
    [n >= 3, () => {
      const [big, small, f] = r.pick(UNITS), k = r.int(2, n >= 5 ? 12 : 9);
      return n >= 6 && r.bool() ? ask(`${k * f} ${small} = ? ${big}`, k) : ask(`${k} ${big} = ? ${small}`, k * f);
    }],
    [n >= 3, () => {
      const price = r.int(5, n >= 5 ? 399 : 99) * 5, paid = (Math.floor(price / 500) + 1) * 500;
      return ask(`Something costs $${(price / 100).toFixed(2)}. You pay with $${paid / 100}. How many cents of change do you get?`, paid - price);
    }],
    [n >= 4, () => {
      const [big, small, f] = r.pick(UNITS.slice(0, 4)), whole = r.int(1, 9), tenth = r.int(1, 9);
      return ask(`${whole}.${tenth} ${big} = ? ${small}`, whole * f + (tenth * f) / 10);
    }],
    [n >= 5, () => {
      const speed = r.int(2, 12) * 10, hours = r.int(2, 6);
      return r.pick([
        () => ask(`A car drives ${speed} km/h for ${hours} hours. How many km does it go?`, speed * hours),
        () => ask(`A train goes ${speed * hours} km in ${hours} hours. What is its speed in km/h?`, speed),
        () => ask(`A bus drives ${speed * hours} km at ${speed} km/h. How many hours does it take?`, hours),
      ])();
    }],
    [n >= 6, () => {
      const per = r.pick([2, 5, 10, 20, 25]), cm = r.int(2, 12);
      return ask(`On a map, 1 cm stands for ${per} km. Two towns are ${cm} cm apart on the map. How many km apart are they?`, per * cm);
    }],
    [n >= 7, () => { const k = r.int(2, 9), [big, small, f] = r.pick([['m²', 'cm²', 10000], ['L', 'cm³', 1000], ['cm²', 'mm²', 100]] as const); return ask(`${k} ${big} = ? ${small}`, k * f); }],
  ];
  return r.pick(kinds.filter(([fits]) => fits))[1]();
}, { calculator: true });
