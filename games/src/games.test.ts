import { readdirSync, readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { describe, expect, it, vi } from 'vitest';
import type { Game } from './kit/game';
import { GRADES } from './kit/grades';
import { puzzle } from './kit/run';

vi.mock('./kit/style.css', () => ({}));

/** The generator every host has, from the host's own script. */
function hostRandom(): (seed: string) => () => number {
  const window: Record<string, unknown> = { addEventListener() {}, innerWidth: 800, innerHeight: 600, localStorage: {}, sessionStorage: {} };
  window.parent = window;
  runInNewContext(readFileSync(new URL('../../shared/games/host.js', import.meta.url), 'utf8'), { window, document: {}, setTimeout, Math });
  return (window.MDMBridge as { random: (seed: string) => () => number }).random;
}
const random = hostRandom();
const modules = import.meta.glob<{ default: Game<unknown, unknown> }>('./games/*/index.tsx', { eager: true });
const SEEDS = 120;

it('every folder is a game', () => {
  expect(Object.keys(modules)).toHaveLength(readdirSync(new URL('./games', import.meta.url)).length);
});

describe.each(Object.entries(modules).map(([path, m]) => [path.split('/')[2], m.default] as const))('%s', (_, g) => {
  it.each(GRADES)('%s: every puzzle can be solved, and isn\'t solved yet', (grade) => {
    const texts = new Set<string>();
    for (let i = 0; i < SEEDS; i++) {
      const seed = String(BigInt(i) * 7919n + 18446744073709000000n - BigInt(i % 3) * 1000003n);
      const p = puzzle(g, { seed, grade }, random);
      const at = `${grade} seed ${seed}: ${JSON.stringify(p).slice(0, 300)}`;
      expect(puzzle(g, { seed, grade }, random), at).toEqual(p);
      const start = g.begin(p), end = g.solve(p);
      expect(JSON.parse(JSON.stringify(end)), `${at} state isn't JSON`).toEqual(end);
      expect(g.check(p, start), `${at} solved from the start`).toBe(false);
      expect(g.check(p, end), `${at} not solved by ${JSON.stringify(end)}`).toBe(true);
      expect(g.ready?.(p, end) ?? true, `${at} not ready`).toBe(true);
      for (const t of [g.prompt(p), g.answer(p), g.given(p, end), g.title?.(p) ?? 'ok', ...[g.say?.(p) ?? 'ok'].flat()]) expect(t, at).toMatch(/^(?!.*(undefined|NaN|null|\[object)).+/s);
      const place = g.place?.(p), number = /-?\d+(\.\d+)?/.exec(g.given(p, end).replace('−', '-'))?.[0];
      if (place) {
        expect(g.check(p, place(start, Number(number))), `${at} calculator's ${number} isn't the answer`).toBe(true);
        expect(place(start, 0.123), at).toBeNull();
      }
      texts.add(JSON.stringify(p));
    }
    // Not the same few again and again.
    expect(texts.size).toBeGreaterThan(4);
  }, 60_000);
});
