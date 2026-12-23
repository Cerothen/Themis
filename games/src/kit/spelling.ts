import type { Rng } from './rng';

const VOWELS = 'aeiou';
/** Misspellings that are words, said the same as the right one: hearing it, nobody could tell. */
const SOUND_ALIKE = ['be', 'inn', 'ad', 'bred', 'red', 'led', 'by', 'bye', 'buy', 'fore', 'too', 'two', 'plum', 'past', 'fir', 'site', 'cell', 'baron', 'aline', 'bore', 'bin', 'lam', 'mussel', 'curser', 'prise', 'yoke', 'wont', 'damn'];
const CONFUSED = [['ie', 'ei'], ['ei', 'ie'], ['our', 'or'], ['ph', 'f'], ['c', 'k']];

function misspell(w: string, r: Rng): string {
  switch (r.int(0, 5)) {
    case 0: { // two neighbours swapped
      if (w.length < 3) return w + w.slice(-1);
      const i = r.int(0, w.length - 2);
      return w.slice(0, i) + w[i + 1] + w[i] + w.slice(i + 2);
    }
    case 1: { // a double letter made single, or the other way around
      const twin = [...w].findIndex((c, i) => c === w[i + 1]);
      if (twin >= 0) return w.slice(0, twin) + w.slice(twin + 1);
      const i = r.int(0, w.length - 1);
      return w.slice(0, i + 1) + w.slice(i);
    }
    case 2: { // another vowel
      const at = [...w].flatMap((c, i) => (VOWELS.includes(c.toLowerCase()) ? [i] : []));
      if (!at.length) return w + 'e';
      const i = r.pick(at);
      return w.slice(0, i) + r.pick([...VOWELS].filter((v) => v !== w[i].toLowerCase())) + w.slice(i + 1);
    }
    case 3: { // a letter left out
      if (w.length <= 3) return w + 'e';
      const i = r.int(1, w.length - 1);
      return w.slice(0, i) + w.slice(i + 1);
    }
    case 4: { // letters that sound alike
      const c = CONFUSED.find(([from]) => w.includes(from));
      return c ? w.replace(c[0], c[1]) : w + 'e';
    }
    default:
      return w.endsWith('e') ? w.slice(0, -1) : w + 'e';
  }
}

/** Different wrong spellings a child could believe. */
export function misspellings(word: string, count: number, r: Rng): string[] {
  const out = new Set<string>();
  for (let i = 0; i < 200 && out.size < count; i++) {
    const w = misspell(word, r);
    if (w.toLowerCase() !== word.toLowerCase() && !SOUND_ALIKE.includes(w)) out.add(w);
  }
  for (let i = 1; out.size < count; i++) out.add(word + word.slice(-1).repeat(i));
  return [...out];
}
