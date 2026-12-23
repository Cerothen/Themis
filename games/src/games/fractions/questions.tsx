import { number, quiz, type Quiz } from '../../kit/quiz';
import type { Rng } from '../../kit/rng';

type Fraction = [number, number];
const gcd = (a: number, b: number): number => (b ? gcd(b, a % b) : a);
const low = ([n, d]: Fraction): Fraction => { const k = gcd(n, d); return [n / k, d / k]; };
const text = ([n, d]: Fraction) => (d === 1 ? String(n) : `${n}/${d}`);
/** A fraction of the given sizes, less than one, in lowest terms. */
const proper = (r: Rng, max: number): Fraction => r.until((): Fraction => { const d = r.int(2, max); return [r.int(1, d - 1), d]; }, ([n, d]) => gcd(n, d) === 1);

/** The answer and three of the fractions near it, no two of them worth the same. */
function choices(answer: Fraction, r: Rng, wrong: Fraction[] = []): string[] {
  const out = [answer], [n, d] = answer;
  const add = (f: Fraction) => { if (out.length < 4 && f[0] > 0 && f[1] > 1 && !out.some((o) => o[0] * f[1] === f[0] * o[1])) out.push(f); };
  wrong.forEach(add);
  for (let i = 1; out.length < 4; i++) add([Math.max(1, n + r.int(-i, i)), Math.max(2, d + r.int(-i, i))]);
  return r.shuffle(out).map(text);
}

const PERCENTS: Fraction[] = [[1, 2], [1, 4], [3, 4], [1, 5], [2, 5], [3, 5], [4, 5], [1, 10], [3, 10], [7, 10], [9, 10], [1, 20], [3, 20], [1, 25], [2, 25]];

/** Parts of a cake, fractions of a number, equal fractions, sums, decimals and percents. */
export default quiz((r, g) => {
  const n = g.n, pick = (ask: string, answer: Fraction, wrong?: Fraction[], more?: Partial<Quiz>): Quiz => ({ text: ask, answer: text(answer), choices: choices(answer, r, wrong), ...more });
  const kinds: [boolean, () => Quiz][] = [
    [n <= 4, () => { const d = r.int(2, g.fracDen + 2), k = r.int(1, d - 1); return pick('What fraction of the cake is yellow?', [k, d], [[d - k, d], [k, d + 1]], { pies: [[k, d]] }); }],
    [n <= 4, () => { const d = r.int(3, g.fracDen + 2), k = r.int(1, d - 1); return number(`A cake is cut in ${d} equal pieces and ${k} ${k === 1 ? 'is' : 'are'} eaten. How many pieces are left?`, d - k, g, r); }],
    [n <= 3, () => { const d = r.pick([2, 4]), k = r.int(1, n === 2 ? 5 : 10); return number(`What is ${d === 2 ? 'half' : 'a quarter'} of ${d * k}?`, k, g, r); }],
    [n >= 3, () => { const [a, d] = proper(r, g.fracDen), k = r.int(2, n >= 6 ? 12 : 6); return number(`What is ${a}/${d} of ${d * k}?`, a * k, g, r); }],
    [n >= 3 && n <= 6, () => { const f = proper(r, n <= 4 ? 5 : 8), k = r.int(2, 4); return pick(`Which fraction is the same as ${text(f)}?`, [f[0] * k, f[1] * k], [[f[0] + k, f[1] + k], [f[0], f[1] * k]]); }],
    [n >= 3 && n <= 6, () => { const d = r.int(3, g.fracDen), a = r.int(1, d - 1), b = r.int(1, d - 1); return a + b < d ? pick(`${a}/${d} + ${b}/${d} = ?`, [a + b, d], [[a + b, 2 * d]]) : a > b ? pick(`${a}/${d} − ${b}/${d} = ?`, [a - b, d], [[a + b, d]]) : pick(`${d - 1}/${d} − ${d - 2}/${d} = ?`, [1, d]); }],
    [n >= 4, () => { const d = r.int(2, g.fracDen), whole = r.int(1, 5), k = r.int(1, d - 1); return number(`${whole} and ${k}/${d} is how many ${['halves', 'thirds', 'quarters', 'fifths', 'sixths', 'sevenths', 'eighths', 'ninths', 'tenths', 'elevenths', 'twelfths'][d - 2]}?`, whole * d + k, g, r); }],
    [n >= 5, () => { const f = proper(r, 8), k = r.int(2, 6); return pick(`Write ${f[0] * k}/${f[1] * k} in lowest terms`, f, [[f[0] + 1, f[1]], [f[0], f[1] + 1]]); }],
    [n >= 5, () => { const [a, b, c, d] = r.shuffle(PERCENTS); const dec = ([x, y]: Fraction) => String(x / y); return { text: `Which decimal is the same as ${text(a)}?`, answer: dec(a), choices: r.shuffle([a, b, c, d]).map(dec) }; }],
    [n >= 6, () => { const f = r.deal(PERCENTS); return number(`What percent is ${text(f)}?`, (f[0] / f[1]) * 100, g, r, { sign: false }); }],
    [n >= 6, () => { const a = proper(r, 6), b = r.until(() => proper(r, 6), (f) => f[1] !== a[1]); return pick(`${text(a)} + ${text(b)} = ?`, low([a[0] * b[1] + b[0] * a[1], a[1] * b[1]]), [[a[0] + b[0], a[1] + b[1]]]); }],
    [n >= 7, () => { const a = proper(r, 7), b = proper(r, 7); return pick(`${text(a)} × ${text(b)} = ?`, low([a[0] * b[0], a[1] * b[1]]), [[a[0] + b[0], a[1] * b[1]], [a[0] * b[0], a[1] + b[1]]]); }],
    [n >= 7, () => { const d = r.int(2, 9), k = r.int(2, 9); return number(`${k} ÷ 1/${d} = ?`, k * d, g, r); }],
    [n >= 8, () => { const a = proper(r, 7), b = r.until(() => proper(r, 7), (f) => f[0] * a[1] !== a[0] * f[1] && f[0] > 1); const q = low([a[0] * b[1], a[1] * b[0]]); return pick(`${text(a)} ÷ ${text(b)} = ?`, q, [[a[0] * b[0], a[1] * b[1]], [q[1], q[0]]]); }],
  ];
  return r.deal(kinds.filter(([fits]) => fits))[1]();
}, { calculator: true });
