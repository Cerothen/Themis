import { number, quiz } from '../../kit/quiz';
import { ops, sum } from '../../kit/sums';

const NAMES = ['Maya', 'Leo', 'Aiden', 'Priya', 'Noah', 'Zara', 'Sam', 'Mei', 'Omar', 'Chloe', 'Jonah', 'Ava'];
const THINGS = ['apples', 'stickers', 'marbles', 'books', 'cookies', 'shells', 'pencils', 'cards', 'blocks', 'stamps'];

export default quiz((r, g) => {
  const [name, friend] = r.shuffle(NAMES), thing = r.pick(THINGS), op = r.pick(ops(g));
  // More than one, so that "bags", "friends" and "apples" are right.
  const [a, b, c] = r.until(() => sum(op, g, r, false), ([x, y]) => x > 1 && y > 1);
  const text = {
    '+': `${name} has ${a} ${thing}. ${friend} gives ${name} ${b} more. How many ${thing} does ${name} have now?`,
    '−': `${name} has ${a} ${thing} and gives ${b} to ${friend}. How many ${thing} does ${name} have left?`,
    '×': `${name} has ${a} bags with ${b} ${thing} in each bag. How many ${thing} is that altogether?`,
    '÷': `${name} shares ${a} ${thing} equally among ${b} friends. How many ${thing} does each friend get?`,
  }[op];
  return number(text, c, g, r, { sign: false });
}, { calculator: true });
