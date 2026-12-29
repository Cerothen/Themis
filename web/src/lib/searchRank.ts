/** Without accents and capitals, so that "ecran" finds "Écran". */
const fold = (s: string) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

/**
 * How well something fits what was typed, best first: its name starts with it (0), a word of the name
 * does (1), it is somewhere in the name (2), or only together with its place or explanation (3). -1: not at all.
 */
export function rank(typed: string, label: string, place = '', more = ''): number {
  const text = fold(typed).trim(), words = text.split(/\s+/).filter(Boolean), name = fold(label);
  if (!words.length) return 0;
  const rest = `${name} ${fold(place)} ${fold(more)}`;
  if (!words.every((w) => rest.includes(w))) return -1;
  if (name.startsWith(text)) return 0;
  if (!words.every((w) => name.includes(w))) return 3;
  return name.split(/[\s-]+/).some((n) => n.startsWith(words[0])) ? 1 : 2;
}
