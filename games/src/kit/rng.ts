/** Draws for a puzzle, all from the host's seeded generator, so a seed always gives the same puzzle. */
export class Rng {
  constructor(private readonly next: () => number) {}
  /** A whole number from min to max, both included. */
  int = (min: number, max: number) => min + Math.floor(this.next() * (Math.max(min, max) - min + 1));
  bool = () => this.next() < 0.5;
  pick = <T>(list: readonly T[]): T => list[Math.floor(this.next() * list.length)];
  shuffle<T>(list: readonly T[]): T[] {
    const out = [...list];
    for (let i = out.length - 1; i > 0; i--) {
      const j = this.int(0, i);
      [out[i], out[j]] = [out[j], out[i]];
    }
    return out;
  }
  /** Shuffled, and never in the order given (when there is another). */
  mix<T>(list: readonly T[]): T[] {
    for (let i = 0; i < 20; i++) {
      const out = this.shuffle(list);
      if (out.some((v, k) => v !== list[k])) return out;
    }
    return [...list.slice(1), ...list.slice(0, 1)];
  }
  /** Draws until one fits; the last one if none does. */
  until<T>(draw: () => T, fits: (v: T) => boolean, tries = 500): T {
    let v = draw();
    for (let i = 1; i < tries && !fits(v); i++) v = draw();
    return v;
  }
}
