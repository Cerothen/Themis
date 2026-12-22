import { number, quiz } from '../../kit/quiz';
import { ops, sum } from '../../kit/sums';

export default quiz((r, g) => {
  const op = r.pick(ops(g));
  const [a, b, c] = sum(op, g, r);
  return number(`${a} ${op} ${b} = ?`, c, g, r);
});
