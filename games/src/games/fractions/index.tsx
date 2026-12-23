import { mix } from '../../kit/mix';
import { quiz } from '../../kit/quiz';
import cake from './cake';
import plates from './plates';
import questions from './questions';

const sign = (d: number) => (d < 0 ? '<' : d > 0 ? '>' : '=');
const choices = ['<', '=', '>'];
const ask = 'Which is bigger, or are they the same?';

/** Which is bigger: whole numbers before fractions, then the same denominator, then different ones. */
const compare = quiz((r, g) => {
  if (g.fracDen < 2) {
    const max = Math.max(g.addMax, 5), a = r.dealt(0, max), b = r.int(0, max);
    return { ask, text: `${a}  ?  ${b}`, answer: sign(a - b), choices, say: ask };
  }
  // To grade 3 always as many parts in both; there are few of those, so they are dealt.
  const alike = g.n <= 3 || r.bool(), sizes = g.fracDen + (g.n <= 3 ? 4 : 0);
  const [n1, d1, n2] = r.deal(Array.from({ length: sizes - 1 }, (_, i) => i + 2).map((d) => Array.from({ length: (d - 1) ** 2 }, (_, i) => [1 + (i % (d - 1)), d, 1 + Math.floor(i / (d - 1))])).reduce((a, b) => a.concat(b), []));
  const d2 = alike ? d1 : r.int(n2 + 1, Math.max(n2 + 1, g.fracDen));
  const pie = (n: number, d: number) => [n, d] as [number, number];
  return { ask, text: `${n1}/${d1}  ?  ${n2}/${d2}`, answer: sign(n1 * d2 - n2 * d1), choices, say: ask, pies: g.n <= 4 ? [pie(n1, d1), pie(n2, d2)] : undefined };
});

/** More and fewer on plates for the youngest, then signs, then also a cake to colour and questions of many kinds. */
export default mix({ plates, compare, cake, questions }, (r, g) => (g.n <= 0 || (g.n === 1 && r.bool()) ? 'plates' : g.n === 1 ? 'compare' : r.deal(['cake', 'compare', 'questions', 'questions'])));
