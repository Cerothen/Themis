/** Times on the timeline of the usage report. Everything is in milliseconds since 1970. */
export interface Span { childId: string; deviceId: string; package: string; start: number; end: number; counted: boolean }
export interface Session extends Omit<Span, 'counted'> { countedMs: number }
export type View = [from: number, to: number];

const parts = new Map<string, Intl.DateTimeFormat>();

/** How far the clocks of a time zone are ahead of UTC at a moment. */
export function offsetAt(at: number, timeZone: string): number {
  let f = parts.get(timeZone);
  if (!f) parts.set(timeZone, (f = new Intl.DateTimeFormat('en-US', { timeZone, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' })));
  const p = Object.fromEntries(f.formatToParts(at).map((x) => [x.type, Number(x.value)]));
  return Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second) - Math.floor(at / 1000) * 1000;
}

/** The moment at which the clocks of a time zone show `local` (written as if it were UTC). */
function fromLocal(local: number, timeZone: string): number {
  const guess = local - offsetAt(local, timeZone);
  return local - offsetAt(guess, timeZone);
}

/** From the start of one day to the end of another, both YYYY-MM-DD. */
export function daysView(from: string, to: string, timeZone: string): View {
  const day = (s: string, more = 0) => { const [y, m, d] = s.split('-').map(Number); return fromLocal(Date.UTC(y, m - 1, d + more), timeZone); };
  return [day(from), day(to, 1)];
}

const S = 1000, M = 60 * S, H = 60 * M, D = 24 * H;
const STEPS = [S, 2 * S, 5 * S, 10 * S, 15 * S, 30 * S, M, 2 * M, 5 * M, 10 * M, 15 * M, 30 * M, H, 2 * H, 3 * H, 6 * H, 12 * H, D, 2 * D, 7 * D, 14 * D, 30 * D];

/** Round times on the clock in a view, at most `most` of them, and how far apart they are. */
export function ticks([from, to]: View, most: number, timeZone: string): { step: number; at: number[] } {
  const step = STEPS.find((s) => (to - from) / s <= most) ?? STEPS[STEPS.length - 1];
  const at: number[] = [];
  for (let local = Math.ceil((from + offsetAt(from, timeZone)) / step) * step; ; local += step) {
    const t = fromLocal(local, timeZone);
    if (t > to) return { step, at };
    if (t >= from && t !== at[at.length - 1]) at.push(t);
  }
}

/** Entries touch when at most a second lies between them: devices send whole seconds. */
const TOUCH = S;

/** One entry from opening an app to leaving it, also when the time stopped counting in between. */
export function sessions(spans: Span[]): Session[] {
  const out: Session[] = [];
  const last = new Map<string, Session>();
  for (const { counted, ...s } of spans) {
    const lane = `${s.childId}|${s.deviceId}`;
    const before = last.get(lane);
    const countedMs = counted ? s.end - s.start : 0;
    if (before && before.package === s.package && s.start - before.end <= TOUCH) {
      before.end = Math.max(before.end, s.end);
      before.countedMs += countedMs;
      continue;
    }
    const next = { ...s, countedMs };
    out.push(next);
    last.set(lane, next);
  }
  return out;
}

/** When time was counted, whatever app was in front. */
export function countedTimes(spans: Span[]): View[] {
  const out: View[] = [];
  for (const s of spans) {
    if (!s.counted) continue;
    const before = out[out.length - 1];
    if (before && s.start - before[1] <= TOUCH) before[1] = Math.max(before[1], s.end);
    else out.push([s.start, s.end]);
  }
  return out;
}

/** How long two stretches overlap. */
export const overlap = (a: View, b: View) => Math.max(0, Math.min(a[1], b[1]) - Math.max(a[0], b[0]));
