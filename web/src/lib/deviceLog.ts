/** Lowest first; a filter shows its level and everything above. */
export const LEVELS = ['D', 'I', 'W', 'E'];
const MAX = 50_000;

/** One line; the lines of a stack trace carry the level of the entry they belong to. */
export type LogLine = { text: string; level: string };
export type LogState = { epoch: number; next: number; lines: LogLine[] };
export const empty: LogState = { epoch: 0, next: 0, lines: [] };

export const levelOf = (l: LogLine) => l.level;

/** Adds a page from the server. A new epoch means that the device sent its log from the start. */
export function append(have: LogState, page: { epoch: number; next: number; lines: string[] }): LogState {
  const fresh = page.epoch !== have.epoch;
  if (!fresh && page.lines.length === 0) return have;
  const lines = fresh ? [] : have.lines.slice();
  let level = lines.at(-1)?.level ?? 'I';
  for (const text of page.lines) {
    // Android's form, then that of the Go apps.
    level = (/^\d{4}-\d\d-\d\dT\S+ ([DIWE]) /.exec(text) ?? /^time=\S+ level=([DIWE])/.exec(text))?.[1] ?? level;
    lines.push({ text, level });
  }
  return { epoch: page.epoch, next: page.next, lines: lines.length > MAX ? lines.slice(-MAX) : lines };
}

export function filterLog(lines: LogLine[], level: string, find: string) {
  const min = LEVELS.indexOf(level);
  const word = find.trim().toLowerCase();
  if (min <= 0 && !word) return lines;
  return lines.filter((l) => LEVELS.indexOf(l.level) >= min && (!word || l.text.toLowerCase().includes(word)));
}
