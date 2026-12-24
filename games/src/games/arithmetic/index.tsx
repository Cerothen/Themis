import type { Grade } from '../../kit/grades';
import { mix } from '../../kit/mix';
import { number, quiz, type Quiz } from '../../kit/quiz';
import type { Rng } from '../../kit/rng';
import { ops, sum } from '../../kit/sums';
import target from './target';

export const ICONS = ['🍎', '⭐', '🐟', '🚗', '🎈', '🌸', '🍪', '🐞', '🍓', '🐸', '🦋', '⚽', '🎁', '🍊', '🐢', '🚀'];

/** Longer sums, doubles, the order of operations, percents and powers, from the grade they start in. */
function more(r: Rng, g: Grade): Quiz {
  const n = g.n, ask = (text: string, answer: number) => number(text, answer, g, r);
  const small = () => r.int(2, n <= 5 ? 9 : 12);
  const kinds: [boolean, () => Quiz][] = [
    [n <= 4, () => { const max = Math.min(Math.floor(g.addMax / 3), 200), a = r.int(1, max), b = r.int(1, max), c = r.int(1, max); return ask(`${a} + ${b} + ${c} = ?`, a + b + c); }],
    [n <= 3, () => { const a = r.int(1, Math.min(g.addMax / 2, 50)); return ask(`Double ${a} = ?`, 2 * a); }],
    [n >= 2 && n <= 4, () => { const a = r.int(2, Math.min(g.addMax / 2, 100)); return ask(`Half of ${2 * a} = ?`, a); }],
    [n >= 1 && n <= 4, () => { const a = r.int(5, Math.min(g.addMax / 2, 400)), b = r.int(1, 9), c = r.int(1, a); return ask(`${a} + ${b} − ${c} = ?`, a + b - c); }],
    [n >= 3 && n <= 5, () => { const a = r.int(2, 9), ten = r.pick(n === 3 ? [10] : [10, 100, 1000]); return r.bool() ? ask(`${a} × ${ten} = ?`, a * ten) : ask(`${a * ten} ÷ ${ten} = ?`, a); }],
    [n >= 4, () => { const a = small(), b = small(), c = r.int(1, 20); return ask(`${a} × ${b} + ${c} = ?`, a * b + c); }],
    [n >= 5, () => { const a = r.int(1, 40), b = small(), c = small(); return ask(`${a} + ${b} × ${c} = ?`, a + b * c); }],
    [n >= 5, () => { const a = small(), b = r.int(2, 9), c = r.int(1, b); return r.bool() ? ask(`${a} × (${b} + ${c}) = ?`, a * (b + c)) : ask(`(${b} + ${a}) × ${c} = ?`, (b + a) * c); }],
    [n >= 5, () => { const a = small(), b = small(); return ask(`${a} × ${b * 10} = ?`, a * b * 10); }],
    [n >= 6, () => { const p = r.pick([5, 10, 20, 25, 50, 75]), all = r.int(1, 25) * 20; return ask(`${p}% of ${all} = ?`, (all * p) / 100); }],
    [n >= 6, () => { const a = small(), b = small(), c = small(); return ask(`${a * b} ÷ ${b} + ${c} = ?`, a + c); }],
    [n >= 7, () => { const a = r.int(2, 15); return r.bool() ? ask(`${a}² = ?`, a * a) : ask(`√${a * a} = ?`, a); }],
    [n >= 7, () => { const a = r.int(2, 12), b = r.int(2, 12); return ask(`−${a} × ${b} = ?`, -a * b); }],
    [n >= 7, () => { const a = r.int(1, 30), b = r.int(1, 30); return ask(`${a} − (−${b}) = ?`, a + b); }],
    [n >= 8, () => { const [a, e] = r.pick([[2, 4], [2, 5], [2, 6], [2, 7], [3, 3], [3, 4], [4, 3], [5, 3], [10, 3], [10, 4]]); return ask(`${a}${'⁰¹²³⁴⁵⁶⁷'[e]} = ?`, a ** e); }],
    [n >= 8, () => { const a = small(), b = r.int(2, 9); return ask(`${b}² + ${a} × ${b} = ?`, b * b + a * b); }],
    [n >= 8, () => { const a = small(), b = small(); return ask(`−${a * b} ÷ (−${b}) = ?`, a); }],
  ];
  return r.deal(kinds.filter(([fits]) => fits))[1]();
}

/** Numbers from a to b. */
const upTo = (a: number, b: number) => Array.from({ length: b - a + 1 }, (_, i) => a + i);
/** What JK is asked: sums to 5, things to count, and the order of the numbers to 10. In one list, so that all of it comes before anything comes back. */
const FIRST: { text: string; answer: number; a?: number; b?: number }[] = [
  ...upTo(1, 4).flatMap((a) => upTo(1, 5 - a).map((b) => ({ text: `${a} + ${b} = ?`, answer: a + b, a, b }))),
  ...upTo(1, 10).map((a) => ({ text: 'How many are there?', answer: a, a, b: 0 })),
  ...upTo(1, 9).map((a) => ({ text: `What number comes right after ${a}?`, answer: a + 1 })),
  ...upTo(2, 10).map((a) => ({ text: `What number comes right before ${a}?`, answer: a - 1 })),
  ...upTo(1, 8).map((a) => ({ text: `What number is between ${a} and ${a + 2}?`, answer: a + 1 })),
];

const sums = quiz((r, g) => {
  if (g.n < 0) { const { text, answer, a, b } = r.deal(FIRST); return number(text, answer, g, r, { things: a && b !== undefined ? { icon: r.pick(ICONS), a, b, op: '+' } : undefined }); }
  if (g.n >= 1 && r.deal(g.n >= 5 ? [true, true, false] : [true, false])) return more(r, g);
  const op = r.deal(ops(g));
  const [a, b, c] = g.n <= 1 ? r.until(() => sum(op, g, r), ([x, y]) => x > 0 && y > 0) : sum(op, g, r);
  // The youngest get something to count.
  const things = g.n <= 1 && (op === '+' || op === '−') ? { icon: r.pick(ICONS), a, b, op } as const : undefined;
  return number(`${a} ${op} ${b} = ?`, c, g, r, { things });
});

/** Sums, and from grade 1 also number tiles to make a sum of. */
export default mix({ sums, target }, (r, g) => (g.n >= 1 ? r.deal(['sums', 'sums', 'target']) : 'sums'));
