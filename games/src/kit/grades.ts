import ranges from './grades.json';

export const GRADES = ['JK', 'SK', 'G1', 'G2', 'G3', 'G4', 'G5', 'G6', 'G7', 'G8'] as const;
export type GradeKey = (typeof GRADES)[number];

/** Number ranges of a grade, from grades.json. */
export interface Ranges {
  addMax: number; subMax: number; mulMax: number; divMax: number; fracDen: number;
  negatives: boolean;
  /** 0: missing addend only; 1: one-step equations; 2: two-step equations. */
  algebra: number;
  patternStep: number;
  /** Tap one of four answers instead of typing. */
  choices: boolean;
}

/** A grade: n is -1 for JK, 0 for SK, then 1 to 8. */
export interface Grade extends Ranges { key: GradeKey; n: number }

export function gradeOf(key: string): Grade {
  const i = Math.max(0, GRADES.indexOf(key as GradeKey));
  const k = GRADES[i];
  return { key: k, n: i - 1, ...(ranges.grades as Record<string, Ranges>)[k] };
}
