import { mix } from '../../kit/mix';
import { number, quiz, type Quiz } from '../../kit/quiz';
import fence from './fence';
import holes from './holes';

const POLYGONS: [string, number][] = [['triangle', 3], ['square', 4], ['rectangle', 4], ['pentagon', 5], ['hexagon', 6], ['octagon', 8]];

const questions = quiz((r, g) => {
  const n = g.n, young = n <= 2;
  const count = (what: string) => {
    const [shape, k] = r.pick(POLYGONS);
    return number(young ? `How many ${what} does this ${shape} have?` : `How many ${what} does ${shape === 'octagon' ? 'an' : 'a'} ${shape} have?`, k, g, r, { sign: false, figure: young ? { shape } : undefined });
  };
  const side = () => r.int(2, 12);
  const kinds: [boolean, () => Quiz][] = [
    [n <= 1, () => {
      const [answer, ...others] = r.shuffle([...POLYGONS.map(([s]) => s), 'circle']);
      // A square is a rectangle too, so the two never stand beside each other.
      const wrong = others.filter((o) => !(answer === 'square' && o === 'rectangle') && !(answer === 'rectangle' && o === 'square')).slice(0, 2);
      return { text: 'What shape is this?', answer, choices: r.shuffle([answer, ...wrong]), figure: { shape: answer } };
    }],
    [true, () => count('sides')],
    [n >= 1, () => count(young ? 'corners' : 'corners (vertices)')],
    [n >= 3, () => { const a = side(), b = side(); return number(`A rectangle is ${a} cm long and ${b} cm wide. What is its perimeter in cm?`, 2 * (a + b), g, r, { sign: false, figure: { shape: 'rect', a, b } }); }],
    [n >= 4, () => { const a = side(), b = side(); return number(`A rectangle is ${a} m long and ${b} m wide. What is its area in square metres?`, a * b, g, r, { sign: false, figure: { shape: 'rect', a, b } }); }],
    [n >= 6, () => { const a = r.int(2, 10) * 2, b = side(); return number(`A triangle has a base of ${a} cm and a height of ${b} cm. What is its area in square cm?`, (a * b) / 2, g, r, { sign: false, figure: { shape: 'tri', a, b } }); }],
    [n >= 8, () => { const a = r.int(2, 8), b = r.int(2, 8), c = r.int(2, 8); return number(`A box is ${a} cm by ${b} cm by ${c} cm. What is its volume in cubic cm?`, a * b * c, g, r, { sign: false, figure: { shape: 'box', a, b, c } }); }],
  ];
  return r.pick(kinds.filter(([fits]) => fits))[1]();
}, { calculator: true });

/** Questions, shapes to put in their holes for the youngest, and rectangles to draw from grade 3. */
export default mix({ questions, holes, fence }, (r, g) => (g.n <= 2 ? (r.int(1, 5) <= 3 ? 'holes' : 'questions') : g.n <= 6 && r.int(1, 5) <= 2 ? 'fence' : 'questions'));
