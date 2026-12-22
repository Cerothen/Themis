import { num, number, quiz } from '../../kit/quiz';

export default quiz((r, g) => {
  const step = r.int(1, g.patternStep) * (g.negatives && r.bool() ? -1 : 1);
  const start = r.int(0, Math.max(10, g.patternStep * 2)) + (step < 0 ? -step * 5 : 0);
  const list = [0, 1, 2, 3, 4].map((i) => start + i * step);
  // Never one of the first two, so that the step can be seen.
  const hidden = r.int(2, 4);
  return number(list.map((v, i) => (i === hidden ? '?' : num(v))).join(', '), list[hidden], g, r, { sign: false, say: 'Which number is missing from the pattern?' });
});
