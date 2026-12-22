import { quiz } from '../../kit/quiz';

const sign = (d: number) => (d < 0 ? '<' : d > 0 ? '>' : '=');
const choices = ['<', '=', '>'];
const say = 'Which is bigger, or are they the same?';

/** Which is bigger: whole numbers before fractions, then the same denominator, then different ones. */
export default quiz((r, g) => {
  if (g.fracDen < 2) {
    const max = Math.max(g.addMax, 5), a = r.int(0, max), b = r.int(0, max);
    return { text: `${a}  ?  ${b}`, answer: sign(a - b), choices, say };
  }
  const d1 = r.int(2, g.fracDen), d2 = g.fracDen <= 4 || r.bool() ? d1 : r.int(2, g.fracDen);
  const n1 = r.int(1, d1 - 1), n2 = r.int(1, d2 - 1);
  const pie = (n: number, d: number) => [n, d] as [number, number];
  return { text: `${n1}/${d1}  ?  ${n2}/${d2}`, answer: sign(n1 * d2 - n2 * d1), choices, say, pies: g.n <= 4 ? [pie(n1, d1), pie(n2, d2)] : undefined };
});
