import { ApiError } from '../api/errors';
import i18n from '../i18n';

/** One thing wrong with a form: the field's path, such as items[2].limitMinutes, and a code or text. */
export interface Problem {
  path: string;
  code: string;
}

/** A problem as shown: gone once the person has changed that part of the form. */
export interface Marked extends Problem {
  was: string;
}

/**
 * The part of a form a problem belongs to. A row of a list counts as a whole, so changing any of
 * its fields takes the mark away; a setting's id has dots of its own.
 */
export function partAt(d: Record<string, unknown>, path: string): unknown {
  const setting = /^settings\.(.+)$/.exec(path);
  if (setting) return (d.settings as Record<string, unknown> | null)?.[setting[1]];
  const m = /^([A-Za-z0-9_]+)(?:\.([A-Za-z0-9_]+))?(?:\[(\d+)\])?/.exec(path);
  if (!m) return undefined;
  let v = d[m[1]];
  if (m[2]) v = (v as Record<string, unknown> | null)?.[m[2]];
  return m[3] === undefined ? v : (v as unknown[] | null)?.[Number(m[3])];
}

/** Whether there is a text at exactly this path. */
export function typedAt(d: Record<string, unknown>, path: string): boolean {
  let v: unknown = d;
  for (const k of path.split(/[.[\]]+/).filter(Boolean)) v = (v as Record<string, unknown> | null | undefined)?.[k];
  return typeof v === 'string' && v !== '';
}

const snap = (d: Record<string, unknown>, path: string) => JSON.stringify(partAt(d, path)) ?? '';
export const mark = (d: Record<string, unknown>, list: Problem[]): Marked[] => list.map((p) => ({ ...p, was: snap(d, p.path) }));
export const stillWrong = (d: Record<string, unknown>, list: Marked[]) => list.filter((p) => snap(d, p.path) === p.was);

/** The field problems in a refused save; none when the refusal is about something else. */
export function problemsOf(e: unknown, prefix = ''): Problem[] {
  if (!(e instanceof ApiError) || e.status !== 422 || !Array.isArray(e.detail)) return [];
  return (e.detail as { location?: string; message?: string }[])
    .filter((x) => x.message)
    .map((x) => ({ path: [prefix, (x.location ?? '').replace(/^body\.?/, '')].filter(Boolean).join('.'), code: x.message! }));
}

// The server's schema checks answer in English sentences; these are the ones a form can meet.
const sentences: [RegExp, string][] = [
  [/^expected length >= 1$/, 'required'],
  [/^expected required property/, 'required'],
  [/^expected length <= (\d+)$/, 'too_long'],
  [/^expected length >= (\d+)$/, 'too_short'],
  [/^expected number >= (-?[\d.]+)$/, 'at_least'],
  [/^expected number <= (-?[\d.]+)$/, 'at_most'],
  [/^expected number to be a multiple of ([\d.]+)$/, 'multiple'],
  [/^expected string to be (?:RFC 3339 )?(?:"?date|date)/, 'date'],
  [/^expected (?:number|integer)/, 'number'],
  [/^expected value to be one of/, 'choose'],
  [/^expected string to match pattern/, 'format'],
];

/** What to tell the person about a problem. */
export function problemText(code: string): string {
  const known = i18n.t(`err.${code}`, { defaultValue: '' });
  if (known && typeof known === 'string') return known;
  for (const [re, key] of sentences) {
    const m = re.exec(code);
    if (m) return i18n.t(`err.${key}`, { n: m[1] });
  }
  return code;
}
