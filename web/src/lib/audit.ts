/** The server's own ids say nothing to a person. */
const ID = /^[0-9A-HJKMNP-TV-Z]{26}$/;
/** Neither do these. */
const HIDDEN = new Set(['command', 'terminal']);

/** What an entry of the activity log holds beside who did what, on one line: "software: Paint 1.2 · group: School". */
export function auditDetails(json: string): string {
  let v: unknown;
  try {
    v = JSON.parse(json);
  } catch {
    return '';
  }
  const text = (x: unknown): string => {
    if (Array.isArray(x)) return x.map(text).filter(Boolean).join(', ');
    return x === null || x === undefined || ID.test(String(x)) ? '' : typeof x === 'object' ? JSON.stringify(x) : String(x);
  };
  if (Array.isArray(v)) return text(v);
  if (!v || typeof v !== 'object') return text(v);
  return Object.entries(v).filter(([k, x]) => !HIDDEN.has(k) && text(x) !== '').map(([k, x]) => `${k}: ${text(x)}`).join(' · ');
}
