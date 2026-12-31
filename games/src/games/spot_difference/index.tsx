import { useState } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import { haptic } from '../../kit/host';
import { Read, read } from '../../kit/read';
import type { Rng } from '../../kit/rng';
import { Svg, useWide } from '../../kit/ui';
import { Drawing, PAINT, SCENES, THINGS, type Look } from './things';

type Kind = 'gone' | 'color' | 'swap' | 'size' | 'count' | 'flip' | 'text' | 'turn' | 'move';
/** How the second picture lies: as it is, mirrored, upside down in a mirror, or turned halfway round. */
type Lie = 'same' | 'mirror' | 'tip' | 'half';
interface Difference { item: number; kind: Kind; words: string }
interface Puzzle { scene: string; lie: Lie; first: (Look | null)[]; second: (Look | null)[]; differences: Difference[]; slips: number; aloud: boolean }
/** Which differences are found, and where a tap found nothing: the picture and the place in it. */
interface State { found: number[]; slips: [side: number, x: number, y: number][] }

const W = 400, H = 300, GAP = 14;
const LIES: Record<Lie, string> = { same: '', mirror: `translate(${W} 0) scale(-1 1)`, tip: `translate(0 ${H}) scale(1 -1)`, half: `rotate(180 ${W / 2} ${H / 2})` };
const LIE_WORDS: Record<Lie, string> = { same: '', mirror: 'The second picture is a mirror image. ', tip: 'The second picture is mirrored upside down. ', half: 'The second picture is turned halfway round. ' };

/** By grade from JK: things in a picture, their size, differences, and by how much a size, a place or an angle differs. */
const LEVELS: [things: number, k: number, differences: number, size: number, move: number, turn: number][] = [
  [6, 1.5, 3, 0.55, 0, 0], [7, 1.4, 3, 0.55, 0, 0], [8, 1.3, 4, 0.6, 0, 0], [9, 1.25, 5, 0.65, 0, 45], [10, 1.2, 5, 0.68, 34, 40],
  [11, 1.15, 6, 0.7, 30, 35], [12, 1.1, 6, 0.73, 26, 30], [12, 1.1, 6, 0.73, 26, 30], [13, 1.05, 7, 0.75, 24, 28], [14, 1, 8, 0.76, 22, 25],
];
const KINDS: Kind[][] = [
  ['gone', 'color', 'swap', 'size'], ['gone', 'color', 'swap', 'size', 'count'], ['gone', 'color', 'swap', 'size', 'count', 'flip', 'text'],
  ['gone', 'color', 'swap', 'size', 'count', 'flip', 'text', 'turn'], ['gone', 'color', 'size', 'count', 'flip', 'text', 'turn', 'move'],
];

/** The digits of a number, two of them swapped. */
function swapped(r: Rng, digits: number): [string, string] {
  const d = r.shuffle(['1', '2', '3', '4', '5', '6', '7', '8', '9']).slice(0, digits), i = r.int(0, digits - 2), e = [...d];
  [e[i], e[i + 1]] = [e[i + 1], e[i]];
  return [d.join(''), e.join('')];
}
/** What a sign says in a grade, and something close to it. */
function numbers(r: Rng, n: number): [string, string] {
  const a = r.int(2, 8), b = r.until(() => r.int(2, 9), (v) => v !== a);
  if (n <= 0) return [String(a), String(b)];
  if (n <= 2) return swapped(r, n + 1);
  if (n === 3) return r.bool() ? [`${a}×${b}`, `${b}×${a}`] : [`${a}×${b}`, `${a}+${b}`];
  if (n === 4) return swapped(r, 4);
  if (n === 5) { const [x, y] = swapped(r, 2), w = r.int(1, 9); return [`${w}.${x}`, `${w}.${y}`]; }
  if (n === 6) return r.bool() ? [`${a}/${a + b}`, `${b}/${a + b}`] : [`${a}/${a + b}`, `${a}/${a + b + 1}`];
  if (n === 7) return r.bool() ? [`−${a}`, `+${a}`] : [`−${a}.${b}`, `−${b}.${a}`];
  return r.bool() ? [`${a}²`, `${a}³`] : [`√${a * a}`, `√${(a + 1) * (a + 1)}`];
}
const LETTERS: [string, string][] = [['b', 'd'], ['p', 'q'], ['m', 'n'], ['E', 'F'], ['O', 'Q'], ['M', 'W'], ['u', 'n'], ['i', 'j'], ['P', 'R'], ['h', 'n'], ['C', 'G'], ['V', 'Y']];
function clocks(r: Rng, n: number): [string, string] {
  const h = r.int(1, 11), at = (hour: number, m: number) => `${hour}:${String(m).padStart(2, '0')}`;
  if (n <= 1) return [at(h, 0), at(h + 1, 0)];
  const m = n <= 3 ? r.pick([0, 15, 30, 45]) : r.int(0, 11) * 5, by = n <= 3 ? 15 : r.pick([10, 15, 20]);
  return [at(h, m), at(h, (m + by) % 60)];
}
const texts = (r: Rng, n: number, thing: string): [string, string] => {
  const { shows } = THINGS[thing];
  const pair = shows === 'time' ? clocks(r, n) : shows === 'number' ? numbers(r, n) : shows === 'letter' ? r.pick(LETTERS) : null;
  return pair ? (r.bool() ? pair : [pair[1], pair[0]]) : ['', ''];
};

const a = (words: string) => `${/^[aeiou]/.test(words) ? 'an' : 'a'} ${words}`;
const many = (n: number, [one, more]: readonly [string, string, ...unknown[]]) => `${n} ${n === 1 ? one : more}`;
const start = (t: string) => t[0].toUpperCase() + t.slice(1);
const radius = (l: Look) => 28 * l.k;

/** Another look for a thing, or null when this kind of difference doesn't suit it. */
function change(r: Rng, n: number, kind: Kind, look: Look, other: string, scene: string): [Look | null, string] | null {
  const t = THINGS[look.thing], [, , , size, move, turn] = LEVELS[n + 1];
  switch (kind) {
    case 'gone': return [null, `The ${t.name} is missing.`];
    case 'color': { if (!t.paint) return null; const color = r.pick(PAINT[look.color].to), what = t.paint === true ? t.name : t.paint, one = (c: string) => (what === 'apples' ? `${c} ${what}` : a(`${c} ${what}`)); return [{ ...look, color }, start(`${one(look.color)} and ${one(color)}.`)]; }
    case 'size': return [{ ...look, k: look.k * size }, `A big ${t.name} and a small ${t.name}.`];
    case 'flip': return t.sided ? [{ ...look, flip: !look.flip }, `The ${t.name} faces the other way.`] : null;
    case 'turn': return t.round ? null : [{ ...look, turn: r.bool() ? turn : -turn }, `The ${t.name} is tilted.`];
    case 'count': {
      if (!t.part) return null;
      const [, , min, max] = t.part, to = look.n === min ? min + 1 : look.n === max ? max - 1 : look.n + (r.bool() ? 1 : -1);
      return [{ ...look, n: to }, `${many(look.n, t.part)} and ${many(to, t.part)}.`];
    }
    case 'text': return t.shows ? [{ ...look, text: other }, `${look.text} and ${other}.`] : null;
    case 'move': { const x = look.x + (look.x > W / 2 ? -move : move); return [{ ...look, x }, `The ${t.name} has moved.`]; }
    case 'swap': {
      const zone = SCENES[scene].zones.find((z) => z.things.includes(look.thing) && look.y >= z.area[1] && look.y <= z.area[3])!, others = zone.things.filter((o) => o !== look.thing && !THINGS[o].shows);
      if (!others.length) return null;
      const thing = r.pick(others), { part } = THINGS[thing];
      return [{ ...look, thing, n: part ? r.int(part[2], part[3]) : 0, text: '' }, start(`${a(t.name)} and ${a(THINGS[thing].name)}.`)];
    }
  }
}

function make(r: Rng, n: number): Puzzle | null {
  const [count, k, wanted] = LEVELS[n + 1];
  // The scene, and from grade 6 how the second picture lies: each pair comes once before one comes back.
  const lies: Lie[] = n <= 5 ? ['same'] : n === 6 ? ['mirror'] : n === 7 ? ['mirror', 'tip'] : ['tip', 'half'];
  const [scene, lie] = r.deal(Object.keys(SCENES).flatMap((s) => lies.map((l): [string, Lie] => [s, l])));
  const { zones } = SCENES[scene], room = zones.map(({ area }) => area[3] - area[1]), total = room.reduce((x, y) => x + y, 0);
  const items: Look[] = [], close: string[] = [];
  for (let i = 0; i < 600 && items.length < count; i++) {
    let at = r.int(1, total), z = 0;
    while (at > room[z]) at -= room[z++];
    // Clocks come with grade 1, like every question about time.
    const thing = r.pick(zones[z].things.filter((t) => n >= 1 || THINGS[t].shows !== 'time')), t = THINGS[thing], [x0, y0, x1, y1] = zones[z].area, edge = 29 * k;
    if (items.filter((o) => o.thing === thing).length >= (n <= 2 ? 1 : 2)) continue;
    const y = y1 - y0 < edge * 2 ? Math.min(H - edge, Math.max(edge, (y0 + y1) / 2)) : r.int(Math.ceil(y0 + edge), Math.floor(y1 - edge));
    const look: Look = { thing, x: r.int(Math.ceil(x0 + edge), Math.floor(x1 - edge)), y: Math.round(y), k, color: r.pick(Object.keys(PAINT)), n: t.part ? r.int(t.part[2], t.part[3]) : 0, text: '', flip: !!t.sided && r.bool(), turn: 0 };
    if (items.some((o) => Math.hypot(o.x - look.x, o.y - look.y) < 56 * k)) continue;
    const [text, other] = texts(r, n, thing);
    items.push({ ...look, text });
    close.push(other);
  }
  if (items.length < count) return null;
  const first: Puzzle['first'] = [...items], second: Puzzle['second'] = [...items], differences: Difference[] = [];
  let kinds: Kind[] = [];
  const free = r.shuffle(items.map((_, i) => i));
  while (differences.length < wanted) {
    if (!free.length) return null;
    if (!kinds.length) kinds = r.shuffle(KINDS[Math.min(n + 1, KINDS.length - 1)]);
    const kind = kinds.pop()!;
    for (const item of free) {
      const made = change(r, n, kind, items[item], close[item], scene);
      if (!made) continue;
      const [look, words] = made;
      // Nothing may slide over a neighbour.
      if (kind === 'move' && items.some((o, i) => i !== item && Math.hypot(o.x - look!.x, o.y - look!.y) < 48 * k)) continue;
      (r.bool() ? first : second)[item] = look;
      differences.push({ item, kind, words });
      free.splice(free.indexOf(item), 1);
      break;
    }
  }
  return { scene, lie, first, second, differences, slips: n <= 2 ? 6 : 5, aloud: n <= 2 };
}

/** Where a difference is in a picture: something missing there is where the other picture has it. */
const spots = (p: Puzzle, d: Difference, side: number): Look[] => { const here = [p.first, p.second][side][d.item], there = [p.second, p.first][side][d.item]; return [here, there].filter((l): l is Look => !!l); };

function View({ p, s, set, finish, live }: ViewProps<Puzzle, State>) {
  const wide = useWide(), [last, setLast] = useState<number | null>(null);
  const x2 = wide ? W + GAP : 0, y2 = wide ? 0 : H + GAP;
  const tap = (side: number) => (e: MouseEvent) => {
    if (!live) return;
    const g = e.currentTarget as SVGGElement, m = g.getScreenCTM();
    if (!m) return;
    const { x, y } = new DOMPoint(e.clientX, e.clientY).matrixTransform(m.inverse());
    // A finger is less exact on a small picture.
    const slop = Math.min(14, 10 / Math.hypot(m.a, m.b));
    const near = p.differences.map((d) => Math.min(...spots(p, d, side).map((l) => Math.hypot(l.x - x, l.y - y) - radius(l)))), hit = near.indexOf(Math.min(...near));
    if (near[hit] <= slop) {
      if (s.found.includes(hit)) return;
      const now = { ...s, found: [...s.found, hit] };
      haptic('SUCCESS');
      setLast(hit);
      if (p.aloud) read([p.differences[hit].words]);
      if (now.found.length === p.differences.length) finish(now); else set(now);
    } else {
      const now: State = { ...s, slips: [...s.slips, [side, Math.round(x), Math.round(y)]] };
      haptic('ERROR');
      if (now.slips.length >= p.slips) finish(now); else set(now);
    }
  };
  const picture = (side: number) => (
    <g key={side} transform={side ? `translate(${x2} ${y2})` : undefined} clip-path="url(#frame)">
      <g transform={side ? LIES[p.lie] : undefined} onClick={tap(side)} role="img" aria-label={side ? 'Second picture' : 'First picture'} style={{ cursor: 'pointer' }}>
        {SCENES[p.scene].back}
        {[p.first, p.second][side].map((look, i) => look && <Drawing key={i} look={look} />)}
        {p.differences.map((d, i) => {
          const found = s.found.includes(i);
          // What was missed is shown when the round is over.
          return (found || !live) && spots(p, d, side).slice(0, 1).map((l) => <g key={i} transform={`translate(${l.x} ${l.y})`}><g class={found && live ? 'pop' : undefined} fill="none"><circle r={radius(l) + 1} stroke="#fff" stroke-width={8} /><circle r={radius(l) + 1} stroke={found ? '#12833f' : '#d6242c'} stroke-width={4.5} stroke-dasharray={found ? undefined : '9 6'} /></g></g>);
        })}
        {s.slips.filter(([of]) => of === side).map(([, x, y], i) => <path key={`x${i}`} d={`M${x - 8} ${y - 8} l16 16 m0 -16 l-16 16`} stroke="#d6242c" stroke-width={5} stroke-linecap="round" />)}
      </g>
    </g>
  );
  const left = p.differences.length - s.found.length;
  return (
    <>
      <p class="tally" role="status" aria-label={`Found ${s.found.length} of ${p.differences.length}. ${p.slips - s.slips.length} wrong taps left.`}>
        <span>{p.differences.map((_, i) => <b key={i} class={i < s.found.length ? 'full' : undefined}>★</b>)}</span>
        <span class="lives">{Array.from({ length: p.slips }, (_, i) => <b key={i} class={i < p.slips - s.slips.length ? 'full' : undefined}>♥</b>)}</span>
      </p>
      <Svg w={wide ? W * 2 + GAP : W} h={wide ? H : H * 2 + GAP} label="Two pictures">
        <defs><clipPath id="frame"><rect width={W} height={H} rx={12} /></clipPath></defs>
        {picture(0)}{picture(1)}
      </Svg>
      <p class="tally words">{last !== null ? <Read text={p.differences[last].words} /> : live && left > 0 ? ' ' : ''}</p>
    </>
  );
}

/** Find everything that isn't the same in two pictures. */
export default game<Puzzle, State>({
  make: (r, g) => r.until(() => make(r, g.n), (p) => p !== null)!,
  begin: () => ({ found: [], slips: [] }),
  check: (p, s) => s.slips.length < p.slips && p.differences.every((_, i) => s.found.includes(i)),
  solve: (p) => ({ found: p.differences.map((_, i) => i), slips: [] }),
  prompt: (p) => `${LIE_WORDS[p.lie]}Find ${p.differences.length} differences`,
  answer: (p) => p.differences.map((d) => d.words.replace(/\.$/, '')).join('; '),
  given(p, s) {
    const missed = p.differences.filter((_, i) => !s.found.includes(i)).map((d) => d.words.replace(/\.$/, ''));
    return `found ${s.found.length} of ${p.differences.length}, ${s.slips.length} wrong ${s.slips.length === 1 ? 'tap' : 'taps'}${missed.length ? `; not found: ${missed.join('; ')}` : ''}`;
  },
  help: () => 'Tap what is not the same',
  View,
});
