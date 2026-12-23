import { game, type Game, type ViewProps } from './game';
import type { Grade } from './grades';
import type { Rng } from './rng';

/** A puzzle of one of several kinds. */
export interface Mixed { kind: string; p: unknown }

/** One game of several kinds of puzzle; `pick` draws the kind. */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function mix(kinds: Record<string, Game<any, any>>, pick: (r: Rng, g: Grade) => string): Game<Mixed, unknown> {
  const of = (m: Mixed) => kinds[m.kind];
  return game<Mixed, unknown>({
    make(r, g) { const kind = pick(r, g); return { kind, p: kinds[kind].make(r, g) }; },
    begin: (m) => of(m).begin(m.p),
    check: (m, s) => of(m).check(m.p, s),
    solve: (m) => of(m).solve(m.p),
    prompt: (m) => of(m).prompt(m.p),
    title: (m) => of(m).title?.(m.p),
    say: (m) => { const k = of(m); return k.say ? k.say(m.p) : k.prompt(m.p); },
    answer: (m) => of(m).answer(m.p),
    given: (m, s) => of(m).given(m.p, s),
    ready: (m, s) => of(m).ready?.(m.p, s) ?? null,
    tries: (m) => { const { tries } = of(m); return (typeof tries === 'function' ? tries(m.p) : tries) ?? 1; },
    help: (m) => of(m).help?.(m.p) ?? '',
    hint: (m, s) => of(m).hint?.(m.p, s) ?? 'Not yet. Look again.',
    again: (m, s) => { const { again } = of(m); return again ? again(m.p, s) : s; },
    calculator: (m) => { const { calculator } = of(m); return !!(typeof calculator === 'function' ? calculator(m.p) : calculator); },
    place: (m) => of(m).place?.(m.p),
    ownPrompt: (m) => of(m).ownPrompt?.(m.p) ?? false,
    View: (v: ViewProps<Mixed, unknown>) => { const { View } = of(v.p); return <View {...v} p={v.p.p} />; },
  });
}
