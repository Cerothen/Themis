/** Draws for a puzzle, all from the host's seeded generator, so a seed always gives the same puzzle. */
export class Rng {
  /** The number of the round for `deal`: hosts give a child's rounds of a game seeds that count up. */
  private turn: number;
  constructor(private readonly next: () => number, seed = '0') { this.turn = Number(seed.replace(/\D/g, '').slice(-15)); }
  /**
   * One from a list, like cards from a shuffled deck: seeds in a row go through the whole list
   * before anything comes back, and then through it in a somewhat other order, so that between two
   * times lie at least two thirds of the list. Something in the list twice comes twice as often.
   * A second `deal` for the same puzzle goes on within what the first dealt: first the kind of
   * question, then the word, each kind with a deck of its own.
   */
  deal<T>(list: readonly T[]): T {
    const n = list.length, round = Math.floor(this.turn / n), third = Math.max(1, Math.ceil(n / 3));
    const order = mixed(Array.from(list, (_, i) => i), n), deck: number[] = [];
    for (let i = 0; i < n; i += third) deck.push(...mixed(order.slice(i, i + third), round * 7 + i));
    const at = this.turn % n, picked = list[deck[at]], same = (l: number[]) => l.filter((i) => list[i] === picked).length;
    this.turn = round * same(deck) + same(deck.slice(0, at));
    return picked;
  }
  /** A whole number from min to max, dealt. */
  dealt = (min: number, max: number) => this.deal(Array.from({ length: max - min + 1 }, (_, i) => min + i));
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

/** Shuffled by a number, without the host's generator. */
function mixed(list: number[], by: number): number[] {
  const out = [...list];
  let a = by % 4294967296 >>> 0;
  for (let i = out.length - 1; i > 0; i--) {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    const j = ((t ^ (t >>> 14)) >>> 0) % (i + 1);
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

/** Every way to take so many from a list. */
export const groups = <T>(list: readonly T[], size: number): T[][] => (size === 0 ? [[]] : list.map((v, i) => groups(list.slice(i + 1), size - 1).map((g) => [v, ...g])).reduce((a, b) => a.concat(b), []));
