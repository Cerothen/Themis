import type { ComponentType } from 'preact';
import type { Grade } from './grades';
import type { Rng } from './rng';

export interface Prefs { reducedMotion: boolean; colorblindMode: boolean; highContrast: boolean }

export interface ViewProps<P, S> {
  p: P;
  s: S;
  set: (s: S | ((old: S) => S)) => void;
  /** Ends the round with this state; check() decides whether it was right. */
  finish: (s: S) => void;
  prefs: Prefs;
  /** False once the round is over, and in a replay. */
  live: boolean;
}

/**
 * One game. A puzzle P comes from the grade and the seed alone. What the child has done so far is
 * the state S, plain JSON: it goes into the report, so a replay shows exactly what the child left.
 */
export interface Game<P, S> {
  make(r: Rng, g: Grade): P;
  /** The state a round starts with. */
  begin(p: P): S;
  /** Whether a state is right. */
  check(p: P, s: S): boolean;
  /** A right state: shown in a replay, and proof in the tests that every puzzle can be solved. */
  solve(p: P): S;
  /** The task, on the screen and in the report. */
  prompt(p: P): string;
  /**
   * Read aloud instead of the prompt; null when reading it is the exercise. A list for several texts
   * on the screen, each lit up word by word.
   */
  say?(p: P): string | string[] | null;
  /** Above the game instead of the prompt, when the prompt says more than the child needs to read. */
  title?(p: P): string | undefined;
  /** In words for the report: the right answer, and what the child did. */
  answer(p: P): string;
  given(p: P, s: S): string;
  /** Shows a Check button that works once this is true. Without it, or with null, the game ends itself with finish. */
  ready?(p: P, s: S): boolean | null;
  /** How often the child may be wrong; the last time ends the round. 1 unless it says so. */
  tries?: number | ((p: P) => number);
  /** What to do, below the game until the first miss. */
  help?(p: P): string;
  /** What is wrong with a state, after a miss with tries left. It must not give the answer away. */
  hint?(p: P, s: S): string;
  /** What is left of a state after such a miss; all of it when not given. */
  again?(p: P, s: S): S;
  /** Offers the calculator of the grade. Not where working it out is the point. */
  calculator?: boolean | ((p: P) => boolean);
  /**
   * Where the calculator's "Use Answer" puts its number: the state with it, or null when it can't be the answer.
   * Undefined for a puzzle that isn't answered with one number.
   */
  place?(p: P): ((s: S, v: number) => S | null) | undefined;
  /** The prompt is part of the game's own picture, so it isn't repeated above it. */
  ownPrompt?(p: P): boolean;
  /** Can't be played without hearing it; say() is spoken at the start. */
  audio?: boolean;
  View: ComponentType<ViewProps<P, S>>;
}

export const game = <P, S>(g: Game<P, S>) => g;
