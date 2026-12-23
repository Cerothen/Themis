import type { Grade } from '../../kit/grades';
import { num, number, quiz, type Quiz } from '../../kit/quiz';
import type { Rng } from '../../kit/rng';

const ICONS = ['🍎', '🍌', '🍇', '⭐', '🌸', '🐟', '🚗', '🎈', '🐞', '🌙', '🍓', '🐸', '🦋', '⚽', '🎁', '🐢', '🚀', '🍕', '🐧', '🌵'];
/** What repeats, in letters. */
const UNITS = ['AB', 'AAB', 'ABB', 'ABC', 'AABB', 'ABAC', 'ABBC', 'AABC', 'ABCB'];

function pictures(r: Rng, n: number): Quiz {
  const unit = r.deal(UNITS.slice(0, n < 0 ? 2 : n === 0 ? 4 : 9)), icons = r.shuffle(ICONS);
  const kinds = new Set(unit).size, long = Math.max(5, unit.length * 2) + r.int(0, 1);
  const list = Array.from({ length: long }, (_, i) => icons[unit.charCodeAt(i % unit.length) - 65]);
  // The first time round shows the whole of what repeats.
  const hidden = n < 0 ? long - 1 : r.int(unit.length, long - 1);
  return { ask: hidden === long - 1 ? 'What comes next?' : 'What is missing?', text: list.map((v, i) => (i === hidden ? '?' : v)).join(' '), answer: list[hidden], choices: r.shuffle(icons.slice(0, kinds + 1)), say: [] };
}

function numbers(r: Rng, g: Grade): Quiz {
  const rules: (() => number[])[] = [() => {
    const step = r.dealt(1, g.patternStep) * (g.negatives && r.bool() ? -1 : 1), start = r.int(0, Math.max(10, g.patternStep * 2)) + (step < 0 ? -step * 5 : 0);
    return [0, 1, 2, 3, 4].map((i) => start + i * step);
  }];
  // Counting back, before there are numbers below zero.
  if (g.n >= 1 && !g.negatives) rules.push(() => { const step = r.dealt(1, Math.max(2, Math.round(g.patternStep / 2))), end = r.int(0, g.patternStep); return [4, 3, 2, 1, 0].map((i) => end + i * step); });
  // Two steps in turn, forward and then forward or back.
  if (g.n >= 4) rules.push(() => { const a = r.int(3, 12), b = r.pick([-2, -1, 1, 2]); let v = r.int(1, 20); return Array.from({ length: 6 }, (_, i) => { const now = v; v += i % 2 ? b : a; return now; }); });
  // Steps that grow by the same each time.
  if (g.n >= 3) rules.push(() => { const by = r.int(1, g.n >= 6 ? 5 : 2); let v = r.int(1, 10), step = r.int(1, 5); return Array.from({ length: 5 }, () => { const now = v; v += step; step += by; return now; }); });
  if (g.n >= 5) rules.push(() => { const by = r.int(2, g.n >= 7 ? 4 : 3), start = r.int(1, 5); return [0, 1, 2, 3, 4].map((i) => start * by ** i); });
  // Each is the two before it together.
  if (g.n >= 6) rules.push(() => { const l = [r.int(1, 6), r.int(1, 9)]; while (l.length < 6) l.push(l[l.length - 1] + l[l.length - 2]); return l; });
  if (g.n >= 5) rules.push(() => { const by = r.pick([2, 3]), end = r.int(1, 8); return [4, 3, 2, 1, 0].map((i) => end * by ** i); });
  // Square numbers, and in grade 8 cubes.
  if (g.n >= 6) rules.push(() => { const from = r.int(1, 7), and = r.int(0, 5), power = g.n >= 8 && r.bool() ? 3 : 2; return [0, 1, 2, 3, 4].map((i) => (from + i) ** power + and); });
  // Times, and then a bit more.
  if (g.n >= 7) rules.push(() => { const by = r.int(2, 3), and = r.int(1, 4); let v = r.int(1, 5); return Array.from({ length: 5 }, () => { const now = v; v = v * by + and; return now; }); });
  const at = r.dealt(0, rules.length - 1), list = rules[at](), last = list.length - 1;
  // Never where the rule couldn't be seen.
  const hidden = r.int(at ? last - 1 : 2, last);
  return number(list.map((v, i) => (i === hidden ? '?' : num(v))).join(', '), list[hidden], g, r, { sign: false, ask: 'Which number is missing?' });
}

export default quiz((r, g) => {
  const q = g.n <= 1 && r.int(1, 3) <= (g.n <= 0 ? 2 : 1) ? pictures(r, g.n) : numbers(r, g);
  // Pictures have no words to read.
  return q.say ? { ...q, say: q.ask } : q;
});
