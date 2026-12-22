import { mix } from '../../kit/mix';
import { number, quiz } from '../../kit/quiz';
import { ops, sum } from '../../kit/sums';
import target from './target';

export const ICONS = ['🍎', '⭐', '🐟', '🚗', '🎈', '🌸', '🍪', '🐞'];

const sums = quiz((r, g) => {
  const op = r.pick(ops(g));
  const [a, b, c] = g.n <= 1 ? r.until(() => sum(op, g, r), ([x, y]) => x > 0 && y > 0) : sum(op, g, r);
  // The youngest get something to count.
  const things = g.n <= 1 && (op === '+' || op === '−') ? { icon: r.pick(ICONS), a, b, op } as const : undefined;
  return number(`${a} ${op} ${b} = ?`, c, g, r, { things });
});

/** Sums, and from grade 1 also number tiles to make a sum of. */
export default mix({ sums, target }, (r, g) => (g.n >= 1 && r.int(1, 5) <= 2 ? 'target' : 'sums'));
