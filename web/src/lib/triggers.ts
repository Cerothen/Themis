import type { Schemas } from '../api/client';
import type { Problem } from './problems';
import { rules } from './validate';

/** When a policy applies: a block that combines others, or one thing a device notices. */
export type Trigger = Schemas['PolicyTrigger'];
export type Kind = NonNullable<Trigger['kind']>;
export type Op = NonNullable<Trigger['op']>;
/** Where an entry is: its number in each list from the outermost block in. */
export type Path = number[];

export const KINDS: Kind[] = ['bluetooth_connected', 'bluetooth_seen', 'wifi', 'wifi_seen', 'charging', 'no_internet'];
/** The kinds that are about one device or network; the others need nothing more. */
export const named = (k?: string) => k === 'bluetooth_connected' || k === 'bluetooth_seen' || isWifi(k);
export const isWifi = (k?: string) => k === 'wifi' || k === 'wifi_seen';
/** As on the server (internal/policy/trigger.go). */
export const MAX_DEPTH = 5;

export const itemsOf = (t: Trigger): Trigger[] => t.items ?? [];
export const isBlock = (t: Trigger) => !!t.op;
/** The outermost entry as a block, so that there is always a list to add to. */
export const asBlock = (t: Trigger): Trigger => (isBlock(t) ? t : { op: 'any', items: [t] });
export const at = (t: Trigger, p: Path): Trigger | undefined => p.reduce<Trigger | undefined>((x, i) => x && itemsOf(x)[i], t);
/** The path as the server names it in its answers. */
export const nameOf = (p: Path) => 'triggers' + p.map((i) => `.items[${i}]`).join('');
const depth = (t: Trigger): number => (isBlock(t) ? 1 + Math.max(0, ...itemsOf(t).map(depth)) : 0);

/** t with the entry at p put through f. */
export function change(t: Trigger, p: Path, f: (x: Trigger) => Trigger): Trigger {
  if (!p.length) return f(t);
  const [i, ...rest] = p;
  return { ...t, items: itemsOf(t).map((x, j) => (j === i ? change(x, rest, f) : x)) };
}
const listAt = (t: Trigger, p: Path, f: (l: Trigger[]) => Trigger[]) => change(t, p, (x) => ({ ...x, items: f(itemsOf(x)) }));
export const remove = (t: Trigger, p: Path) => listAt(t, p.slice(0, -1), (l) => l.filter((_, i) => i !== p[p.length - 1]));
export const insert = (t: Trigger, p: Path, x: Trigger) => listAt(t, p.slice(0, -1), (l) => [...l.slice(0, p[p.length - 1]), x, ...l.slice(p[p.length - 1])]);

const within = (outer: Path, p: Path) => outer.every((x, i) => p[i] === x);

/** Whether the entry at `from` can go in front of what is at `to`: not into itself, nor too deep. */
export function fits(t: Trigger, from: Path, to: Path): boolean {
  const x = at(t, from);
  return !!x && !within(from, to) && to.length + depth(x) <= MAX_DEPTH;
}

/** Moves the entry at `from` in front of what is at `to` now. */
export function move(t: Trigger, from: Path, to: Path): Trigger {
  const x = at(t, from);
  if (!x || !fits(t, from, to)) return t;
  const level = from.length - 1;
  const after = remove(t, from);
  // Without it, everything behind it in the same list is one place further up.
  const shifts = to.length > level && within(from.slice(0, level), to) && to[level] > from[level];
  return insert(after, shifts ? to.map((n, i) => (i === level ? n - 1 : n)) : to, x);
}

/** Where the arrow of an entry takes it: past its neighbour, into a neighbouring block, or out of its own. */
export function step(t: Trigger, p: Path, by: -1 | 1): Path | undefined {
  const up = p.slice(0, -1);
  const i = p[p.length - 1];
  const next = at(t, [...up, i + by]);
  const into = next && isBlock(next) ? [...up, i + by, by < 0 ? itemsOf(next).length : 0] : undefined;
  if (into && fits(t, p, into)) return into;
  if (next) return [...up, by < 0 ? i - 1 : i + 2];
  if (!up.length) return undefined;
  return by < 0 ? up : [...up.slice(0, -1), up[up.length - 1] + 1];
}

/** Every single trigger in it. */
export const leaves = (t: Trigger): Trigger[] => (isBlock(t) ? itemsOf(t).flatMap(leaves) : [t]);

/** Whether it is met while only triggers for which `on` holds are. */
export function met(t: Trigger, on: (x: Trigger) => boolean): boolean {
  if (!isBlock(t)) return on(t);
  const l = itemsOf(t);
  return l.length > 0 && (t.op === 'all' ? l.every((x) => met(x, on)) : l.some((x) => met(x, on)));
}

/** As a sentence, with brackets where one combination is inside another. */
export function sentence(t: Trigger, word: (x: Trigger) => string, join: Record<Op, string>, top = true): string {
  if (!isBlock(t)) return word(t);
  const l = itemsOf(t).map((x) => sentence(x, word, join, false)).filter(Boolean);
  const s = l.join(` ${join[t.op!]} `);
  return top || l.length < 2 ? s.replace(/^\((.*)\)$/s, l.length === 1 ? '$1' : '$&') : `(${s})`;
}

/** What is wrong, by the same codes and paths as on the server. */
export function triggerProblems(t: Trigger | null | undefined): Problem[] {
  const out: Problem[] = [];
  const walk = (x: Trigger, p: Path) => {
    const add = (code: string, field = '') => { if (code) out.push({ path: nameOf(p) + field, code }); };
    if (isBlock(x)) {
      if (!itemsOf(x).length) add('trigger_empty');
      itemsOf(x).forEach((y, i) => walk(y, [...p, i]));
      return;
    }
    if (!named(x.kind)) return;
    const name = (x.name ?? '').trim();
    const address = (x.address ?? '').trim();
    if (!name && (isWifi(x.kind) || !address)) add('required', '.name');
    else if (isWifi(x.kind)) add(rules.ssid(name), '.name');
    add(rules.mac(address), '.address');
  };
  if (t) walk(t, []);
  return out;
}
