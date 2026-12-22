import { num, number, quiz } from '../../kit/quiz';
import { ops, sum } from '../../kit/sums';

/** A missing addend to grade 4, then one-step equations, then two steps in grades 7 and 8. */
export default quiz((r, g) => {
  if (g.algebra === 0) {
    const [a, b, c] = sum('+', g, r);
    return r.bool() ? number(`? + ${b} = ${c}`, a, g, r) : number(`${a} + ? = ${c}`, b, g, r);
  }
  if (g.algebra === 1) {
    const op = r.pick(ops(g));
    const [a, b, c] = sum(op, g, r);
    return number(`x ${op} ${b} = ${c}\nx = ?`, a, g, r);
  }
  const m = r.int(2, 9), k = r.int(1, 30), x = r.int(g.negatives ? -10 : 0, 20);
  return r.bool() ? number(`${m}x + ${k} = ${num(m * x + k)}\nx = ?`, x, g, r) : number(`${m}x − ${k} = ${num(m * x - k)}\nx = ?`, x, g, r);
});
