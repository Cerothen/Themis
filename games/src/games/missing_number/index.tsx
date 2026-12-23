import type { Grade } from '../../kit/grades';
import { num, number, quiz, type Quiz } from '../../kit/quiz';
import type { Rng } from '../../kit/rng';
import { ops, sum } from '../../kit/sums';

/** To grade 4: the first or second number of any sum the grade has learned, or two sides that are the same. */
function hole(r: Rng, g: Grade): Quiz {
  if (g.n >= 1 && r.int(1, 4) === 1) {
    const max = Math.min(Math.floor(g.addMax / 2), 100), a = r.int(1, max), b = r.int(1, max), c = r.int(0, a + b);
    return r.bool() ? number(`${a} + ${b} = ${c} + ?`, a + b - c, g, r) : number(`? + ${c} = ${a} + ${b}`, a + b - c, g, r);
  }
  const op = r.deal(ops(g)), [a, b, c] = sum(op, g, r);
  // 0 ÷ ? has many answers.
  return r.bool() || (op === '÷' && a === 0) ? number(`? ${op} ${b} = ${c}`, a, g, r) : number(`${a} ${op} ? = ${c}`, b, g, r);
}

const LETTERS = ['x', 'n', 'y', 'a', 'k', 'm'];

/** Equations with one step. */
function one(r: Rng, g: Grade): Quiz {
  // Not "x × 3".
  const op = r.deal(ops(g)), v = r.pick(op === '×' ? LETTERS.slice(1) : LETTERS), [a, b, c] = sum(op, g, r);
  const ask = (text: string, answer: number) => number(`${text}\n${v} = ?`, answer, g, r);
  const back = op === '÷' && a === 0;
  return r.deal([
    () => ask(`${v} ${op} ${b} = ${c}`, a),
    () => ask(`${c} = ${v} ${op} ${b}`, a),
    () => (back ? ask(`${v} ${op} ${b} = ${c}`, a) : ask(`${a} ${op} ${v} = ${c}`, b)),
    () => { const m = r.int(2, 9), x = r.int(1, 12), k = r.int(1, 20); return ask(`${m}${v} + ${k} = ${m * x + k}`, x); },
  ])();
}

/** Equations with two or more steps. */
function two(r: Rng, g: Grade): Quiz {
  const v = r.pick(LETTERS), m = r.int(2, 9), k = r.int(1, 30), x = r.int(g.negatives ? -10 : 0, 20);
  const ask = (text: string, answer = x) => number(`${text}\n${v} = ?`, answer, g, r);
  const plus = (n: number) => (n < 0 ? `− ${-n}` : `+ ${n}`);
  const kinds: (() => Quiz)[] = [
    () => ask(`${m}${v} + ${k} = ${num(m * x + k)}`),
    () => ask(`${m}${v} − ${k} = ${num(m * x - k)}`),
    () => ask(`${k} − ${m}${v} = ${num(k - m * x)}`),
    () => ask(`${m}(${v} + ${k}) = ${num(m * (x + k))}`),
    () => ask(`${v}/${m} + ${k} = ${num(x + k)}`, m * x),
  ];
  if (g.n >= 8) kinds.push(
    () => { const l = r.until(() => r.int(1, 9), (t) => t !== m); return ask(`${Math.max(m, l)}${v} ${plus(k)} = ${Math.min(m, l) === 1 ? '' : Math.min(m, l)}${v} ${plus(k + (Math.max(m, l) - Math.min(m, l)) * x)}`); },
    () => ask(`${m}${v} + ${v} − ${k} = ${num((m + 1) * x - k)}`),
    () => { const root = r.int(2, 12); return number(`${v}² + ${k} = ${root * root + k}, ${v} > 0\n${v} = ?`, root, g, r); },
  );
  return r.deal(kinds)();
}

/** A missing number to grade 4, then one-step equations, then more steps in grades 7 and 8. */
export default quiz((r, g) => [hole, one, two][g.algebra](r, g));
