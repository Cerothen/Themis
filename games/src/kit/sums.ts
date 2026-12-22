import type { Grade } from './grades';
import type { Rng } from './rng';

export type Op = '+' | '−' | '×' | '÷';
/** The operations a grade has learned. */
export const ops = (g: Grade): Op[] => (['+', '−', '×', '÷'] as Op[]).filter((_, i) => [g.addMax, g.subMax, g.mulMax, g.divMax][i] > 0);

/** Two numbers and their result within the grade's ranges. */
export function sum(op: Op, g: Grade, r: Rng, negatives = g.negatives): [number, number, number] {
  switch (op) {
    case '−': { const a = r.int(1, g.subMax), b = r.int(0, negatives ? g.subMax : a); return [a, b, a - b]; }
    // No factor of zero: "x × 0 = 0" has no single answer.
    case '×': { const a = r.int(1, g.mulMax), b = r.int(1, g.mulMax); return [a, b, a * b]; }
    case '÷': { const b = r.int(1, g.divMax), q = r.int(0, g.divMax); return [b * q, b, q]; }
    default: { const a = r.int(0, g.addMax), b = r.int(0, g.addMax - a); return [a, b, a + b]; }
  }
}
