import { mix } from '../../kit/mix';
import { number, quiz, type Quiz } from '../../kit/quiz';
import fence from './fence';
import holes from './holes';

const POLYGONS: [string, number][] = [['triangle', 3], ['square', 4], ['rectangle', 4], ['pentagon', 5], ['hexagon', 6], ['heptagon', 7], ['octagon', 8], ['decagon', 10]];
/** Flat sides (faces), edges and corners (vertices). */
const SOLIDS: [string, number, number, number][] = [['cube', 6, 12, 8], ['rectangular box', 6, 12, 8], ['square pyramid', 5, 8, 5], ['triangular prism', 5, 9, 6], ['triangular pyramid', 4, 6, 4], ['pentagonal prism', 7, 15, 10], ['hexagonal prism', 8, 18, 12]];
/** Things with a shape that everyone knows. */
const LIKE: [string, string][] = [['a dice', 'cube'], ['a basketball', 'sphere'], ['a soup can', 'cylinder'], ['an ice cream cone', 'cone'], ['a marble', 'sphere'], ['a party hat', 'cone'], ['a drum', 'cylinder'], ['an ice cube', 'cube'], ['the Earth', 'sphere'], ['a candle', 'cylinder'], ['a traffic cone', 'cone']];
const FLAT: [string, string][] = [['a stop sign', 'octagon'], ['a coin', 'circle'], ['a door', 'rectangle'], ['a slice of pizza', 'triangle'], ['a clock', 'circle'], ['a chess board', 'square'], ['a dollar bill', 'rectangle'], ['one cell of a honeycomb', 'hexagon'], ['a wheel', 'circle'], ['a yield sign', 'triangle']];
const an = (w: string) => `${/^[aeiou]/.test(w) ? 'an' : 'a'} ${w}`;

const questions = quiz((r, g) => {
  const n = g.n, young = n <= 2, polygons = n <= 0 ? POLYGONS.slice(0, 5) : n <= 2 ? POLYGONS.filter(([, k]) => k !== 7 && k !== 10) : POLYGONS;
  const count = (what: string) => {
    const [shape, k] = r.deal(polygons);
    return number(young ? `How many ${what} does this ${shape} have?` : `How many ${what} does ${an(shape)} have?`, k, g, r, { sign: false, figure: young ? { shape } : undefined });
  };
  const ask = (text: string, answer: number, figure?: Quiz['figure']) => number(text, answer, g, r, { sign: false, figure });
  const side = () => r.int(2, 12);
  const like = (list: [string, string][]): Quiz => { const [thing, answer] = r.deal(list), others = [...new Set(list.map(([, s]) => s))].filter((s) => s !== answer && !(answer === 'square' && s === 'rectangle') && !(answer === 'rectangle' && s === 'square')); return { text: `What shape is ${thing}?`, answer, choices: r.shuffle([answer, ...r.shuffle(others).slice(0, 2)]) }; };
  const kinds: [boolean, () => Quiz][] = [
    [n <= 1, () => {
      const [answer, ...others] = r.shuffle([...polygons.map(([s]) => s), 'circle']);
      // A square is a rectangle too, so the two never stand beside each other.
      const wrong = others.filter((o) => !(answer === 'square' && o === 'rectangle') && !(answer === 'rectangle' && o === 'square')).slice(0, 2);
      return { text: 'What shape is this?', answer, choices: r.shuffle([answer, ...wrong]), figure: { shape: answer } };
    }],
    [n <= 5, () => count('sides')],
    [n >= 1 && n <= 5, () => count(young ? 'corners' : 'corners (vertices)')],
    [n >= 0 && n <= 2, () => like(FLAT)],
    [n >= 1 && n <= 3, () => like(LIKE)],
    [n >= 1 && n <= 3, () => { const [a, b] = r.shuffle(polygons); return ask(`You cut out ${an(a[0])} and ${an(b[0])}. How many sides do they have together?`, a[1] + b[1]); }],
    [n >= 2 && n <= 7, () => { const [s, faces, edges, corners] = r.deal(n <= 3 ? SOLIDS.slice(0, 3) : SOLIDS), k = r.dealt(0, 2); return ask(`How many ${['faces', 'edges', 'corners (vertices)'][k]} does a ${s} have?`, [faces, edges, corners][k]); }],
    [n >= 3 && n <= 6, () => { const what = r.deal([['a square', 4], ['a rectangle that is not a square', 2], ['a triangle with three equal sides', 3], ['a regular pentagon', 5], ['a regular hexagon', 6]] as const); return ask(`How many lines of symmetry does ${what[0]} have?`, what[1]); }],
    [n >= 3, () => { const a = side(), b = side(); return ask(`A rectangle is ${a} cm long and ${b} cm wide. What is its perimeter in cm?`, 2 * (a + b), { shape: 'rect', a, b }); }],
    [n >= 3 && n <= 6, () => { const [s, k] = r.pick(POLYGONS.filter(([p]) => p !== 'rectangle')), a = side(); return ask(`Every side of ${an(s)} is ${a} cm long. What is its perimeter in cm?`, k * a, { shape: s }); }],
    [n >= 4, () => { const a = side(), b = side(); return ask(`A rectangle is ${a} m long and ${b} m wide. What is its area in square metres?`, a * b, { shape: 'rect', a, b }); }],
    [n >= 4, () => { const a = side(), b = side(); return ask(`A rectangle has a perimeter of ${2 * (a + b)} cm and is ${a} cm long. How many cm wide is it?`, b); }],
    [n >= 4 && n <= 7, () => { const deg = r.pick([r.int(2, 17) * 5, 90, r.int(19, 35) * 5]); return { text: `What kind of angle is ${deg}°?`, answer: deg < 90 ? 'acute' : deg > 90 ? 'obtuse' : 'right', choices: ['acute', 'right', 'obtuse'] }; }],
    [n >= 5, () => { const a = side(), b = side(); return ask(`A rectangle has an area of ${a * b} cm² and is ${a} cm long. How many cm wide is it?`, b); }],
    [n >= 5, () => { const a = r.int(4, 16) * 5, b = r.int(4, 16) * 5; return ask(`Two angles of a triangle are ${a}° and ${b}°. How many degrees is the third?`, 180 - a - b); }],
    [n >= 5, () => { const a = r.int(2, 34) * 5; return r.bool() && a < 90 ? ask(`Two angles make a right angle together. One is ${a}°. How many degrees is the other?`, 90 - a) : ask(`Two angles make a straight line together. One is ${a}°. How many degrees is the other?`, 180 - a); }],
    [n >= 6, () => { const a = r.int(2, 10) * 2, b = side(); return ask(`A triangle has a base of ${a} cm and a height of ${b} cm. What is its area in square cm?`, (a * b) / 2, { shape: 'tri', a, b }); }],
    [n >= 6, () => { const a = side(), b = side(); return ask(`A parallelogram has a base of ${a} cm and a height of ${b} cm. What is its area in square cm?`, a * b); }],
    [n >= 6, () => { const a = side(), b = side(), h = r.int(1, 6) * 2; return ask(`A trapezoid has parallel sides of ${a} cm and ${b} cm and a height of ${h} cm. What is its area in square cm?`, ((a + b) * h) / 2); }],
    [n >= 6, () => { const a = r.int(2, 9); return r.bool() ? ask(`A circle has a radius of ${a} cm. What is its diameter in cm?`, 2 * a) : ask(`A circle has a diameter of ${2 * a} cm. What is its radius in cm?`, a); }],
    [n >= 7, () => { const a = r.int(2, 6); return r.bool() ? ask(`A cube has edges of ${a} cm. What is its volume in cubic cm?`, a ** 3) : ask(`A cube has edges of ${a} cm. What is its surface area in square cm?`, 6 * a * a); }],
    [n >= 7, () => { const [s, k] = r.pick(POLYGONS.filter(([p]) => p !== 'heptagon' && p !== 'rectangle')); return ask(`All the angles inside ${an(s)} are added up. How many degrees is that?`, (k - 2) * 180, { shape: s }); }],
    [n >= 7, () => { const d = r.int(1, 9) * 10; return ask(`A circle has a diameter of ${d} cm. Use 3.14 for π. How many cm is it around, to the nearest cm?`, Math.round((d * 314) / 100)); }],
    [n >= 7, () => { const a = r.int(2, 8), b = r.int(2, 8), c = r.int(2, 8); return ask(`A box is ${a} cm by ${b} cm by ${c} cm. What is its volume in cubic cm?`, a * b * c, { shape: 'box', a, b, c }); }],
    [n >= 8, () => { const a = r.int(2, 7), b = r.int(2, 7), c = r.int(2, 7); return ask(`A box is ${a} cm by ${b} cm by ${c} cm. What is its surface area in square cm?`, 2 * (a * b + b * c + a * c), { shape: 'box', a, b, c }); }],
    [n >= 8, () => { const rad = r.int(1, 5) * 10; return ask(`A circle has a radius of ${rad} cm. Use 3.14 for π. What is its area in square cm?`, Math.round((rad * rad * 314) / 100)); }],
    [n >= 8, () => { const [a, b, c] = r.pick([[3, 4, 5], [6, 8, 10], [5, 12, 13], [8, 15, 17], [9, 12, 15], [7, 24, 25]]); return r.bool() ? ask(`A right triangle has short sides of ${a} cm and ${b} cm. How many cm is the longest side?`, c) : ask(`A right triangle has a longest side of ${c} cm and a short side of ${a} cm. How many cm is the other side?`, b); }],
  ];
  return r.deal(kinds.filter(([fits]) => fits))[1]();
}, { calculator: true });

/** Questions, shapes to put in their holes for the youngest, and rectangles to draw from grade 3. */
export default mix({ questions, holes, fence }, (r, g) => (g.n > 6 ? 'questions' : r.deal(['questions', 'questions', g.n <= 2 ? 'holes' : 'fence'])));
