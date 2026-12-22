import { mix } from '../../kit/mix';
import { quiz } from '../../kit/quiz';
import cake from './cake';
import plates from './plates';

const sign = (d: number) => (d < 0 ? '<' : d > 0 ? '>' : '=');
const choices = ['<', '=', '>'];
const ask = 'Which is bigger, or are they the same?';

/** Which is bigger: whole numbers before fractions, then the same denominator, then different ones. */
const compare = quiz((r, g) => {
  if (g.fracDen < 2) {
    const max = Math.max(g.addMax, 5), a = r.int(0, max), b = r.int(0, max);
    return { ask, text: `${a}  ?  ${b}`, answer: sign(a - b), choices, say: ask };
  }
  const d1 = r.int(2, g.fracDen), d2 = g.fracDen <= 4 || r.bool() ? d1 : r.int(2, g.fracDen);
  const n1 = r.int(1, d1 - 1), n2 = r.int(1, d2 - 1);
  const pie = (n: number, d: number) => [n, d] as [number, number];
  return { ask, text: `${n1}/${d1}  ?  ${n2}/${d2}`, answer: sign(n1 * d2 - n2 * d1), choices, say: ask, pies: g.n <= 4 ? [pie(n1, d1), pie(n2, d2)] : undefined };
});

/** More and fewer on plates for the youngest, then signs, then also a cake to colour. */
export default mix({ plates, compare, cake }, (r, g) => (g.n <= 0 || (g.n === 1 && r.bool()) ? 'plates' : g.n >= 2 && r.bool() ? 'cake' : 'compare'));
