import { game, type ViewProps } from '../../kit/game';
import { Read } from '../../kit/read';
import { cx, Drag, Split } from '../../kit/ui';

interface Performer { kind: string; hat: string; size: number }
/** a, b, c are performers, at is a podium counted from the left. */
type Clue = { is: 'at' | 'notAt'; a: number; at: number } | { is: 'left' | 'next' | 'apart'; a: number; b: number } | { is: 'between'; a: number; b: number; c: number } | { is: 'size'; order: 'places' | 'line'; first: 'biggest' | 'smallest' };
/** Exactly one line-up fits every clue. */
interface Puzzle { performers: Performer[]; clues: Clue[]; hats: boolean; answer: number[] }
/** The performer on each podium, from the left. */
type State = (number | null)[];

const FACES: Record<string, string> = { penguin: '🐧', lion: '🦁', elephant: '🐘', bear: '🐻', monkey: '🐵', tiger: '🐯', panda: '🐼', koala: '🐨', frog: '🐸', pig: '🐷', rabbit: '🐰', fox: '🦊' };
const HATS: Record<string, string> = { red: '#ff5c5c', blue: '#5c9cff', yellow: '#ffd24d', green: '#5fd068', purple: '#b07cff', orange: '#ff9f43', white: '#f5f7fa' };
/** The place each podium stands for: 1st in the middle, 2nd to its left, 3rd to its right. */
const places = (n: number) => (n === 3 ? [2, 1, 3] : n === 4 ? [4, 2, 1, 3] : [4, 2, 1, 3, 5]);
const nth = (k: number) => ['1st', '2nd', '3rd', '4th', '5th'][k - 1];

function holds(p: Pick<Puzzle, 'performers'>, c: Clue, line: number[]): boolean {
  const at = (x: number) => line.indexOf(x);
  switch (c.is) {
    case 'at': return line[c.at] === c.a;
    case 'notAt': return line[c.at] !== c.a;
    case 'left': return at(c.a) < at(c.b);
    case 'next': return Math.abs(at(c.a) - at(c.b)) === 1;
    case 'apart': return Math.abs(at(c.a) - at(c.b)) !== 1;
    case 'between': return (at(c.a) - at(c.b)) * (at(c.a) - at(c.c)) < 0;
    case 'size': { const by = (c.order === 'line' ? line.map((_, i) => i) : places(line.length)).map((k, i) => [k, p.performers[line[i]].size]).sort((a, b) => a[0] - b[0]); return by.every(([, z], i) => !i || (by[i - 1][1] > z) === (c.first === 'biggest')); }
  }
}

function text(p: Pick<Puzzle, 'performers' | 'hats'>, c: Clue): string {
  const n = p.performers.length, who = (i: number) => (p.hats ? `the one in the ${p.performers[i].hat} hat` : `the ${p.performers[i].kind}`), place = (i: number) => `${nth(places(n)[i])} place`;
  const t = (() => {
    switch (c.is) {
      case 'at': return `${who(c.a)} wins ${place(c.at)}`;
      case 'notAt': return `${who(c.a)} does not win ${place(c.at)}`;
      case 'left': return `${who(c.a)} is somewhere left of ${who(c.b)}`;
      case 'next': return `${who(c.a)} is next to ${who(c.b)}`;
      case 'apart': return `${who(c.a)} is not next to ${who(c.b)}`;
      case 'between': return `${who(c.a)} is somewhere between ${who(c.b)} and ${who(c.c)}`;
      case 'size': { const last = c.first === 'biggest' ? 'smallest' : 'biggest'; return c.order === 'line' ? `the ${c.first} stands on the left, the ${last} on the right and the other in the middle` : `the ${c.first} wins 1st place, the next ${c.first} 2nd and the ${last} ${nth(n)}`; }
    }
  })();
  return t[0].toUpperCase() + t.slice(1) + '.';
}

const orders = (n: number): number[][] => (n === 0 ? [[]] : orders(n - 1).flatMap((o) => Array.from({ length: n }, (_, i) => [...o.slice(0, i), n - 1, ...o.slice(i)])));

function Face({ who, n, small }: { who: Performer; n: number; small?: boolean }) {
  const size = (small ? 8 : 9) * (0.72 + (0.42 * who.size) / (n - 1));
  return <span class="performer" style={{ fontSize: '28px' }} ref={(e) => { if (e) e.style.fontSize = `clamp(28px, ${size}vmin, 84px)`; }}><i style={{ background: HATS[who.hat] }} />{FACES[who.kind]}</span>;
}

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  const n = p.performers.length;
  const put = (who: number, podium: number) => set((old) => { const from = old.indexOf(who); return old.map((v, i) => (i === podium ? who : v === who ? null : v)).map((v, i) => (from >= 0 && i === from ? old[podium] : v)); });
  return (
    <Split board={
      <div class="podiums">
        {places(n).map((k, i) => (
          <div key={i} class="podium" data-drop={i}>
            {s[i] !== null && <Drag disabled={!live} label={p.performers[s[i]!].kind} onDrop={(d) => put(s[i]!, Number(d))} onTap={() => set((old) => old.map((v, j) => (j === i ? null : v)))}><Face who={p.performers[s[i]!]} n={n} /></Drag>}
            <b style={{ height: `${50 - k * 6}%` }}>{nth(k)}</b>
          </div>
        ))}
      </div>
    }>
      <ul class={cx("clues", p.clues.length > 3 && "many")}>{p.clues.map((c, i) => <li key={i} style={!live && s.every((v) => v !== null) ? { borderColor: holds(p, c, s as number[]) ? '#8bd17c' : '#ff8a80' } : undefined}><Read text={text(p, c)} /></li>)}</ul>
      <div class="tray">{p.performers.map((who, i) => !s.includes(i) && <Drag key={i} disabled={!live} label={p.hats ? `${who.hat} hat` : who.kind} onDrop={(d) => put(i, Number(d))} onTap={() => { const free = s.indexOf(null); if (free >= 0) put(i, free); }}><Face who={who} n={n} small /></Drag>)}</div>
    </Split>
  );
}

/** What JK and SK are asked: to go by size in some way, or (null) by who wins what. */
const SIZES: (Clue | null)[] = [{ is: 'size', order: 'places', first: 'biggest' }, { is: 'size', order: 'line', first: 'smallest' }, null, { is: 'size', order: 'places', first: 'smallest' }, { is: 'size', order: 'line', first: 'biggest' }, null];

/** Put the performers on the podiums so that every clue is true. */
export default game<Puzzle, State>({
  make(r, g) {
    const n = g.n <= 2 ? 3 : g.n <= 5 ? 4 : 5, hats = r.shuffle(Object.keys(HATS));
    const performers = r.shuffle(r.shuffle(Object.keys(FACES)).slice(0, n).map((kind, i) => ({ kind, hat: hats[i], size: i })));
    const all = orders(n), fits = (clues: Clue[]) => all.filter((line) => clues.every((c) => holds({ performers }, c, line)));
    const bySize = g.n <= 0 && r.deal(SIZES);
    if (bySize) return { performers, clues: [bySize], hats: false, answer: fits([bySize])[0] };
    for (;;) {
      const line = r.shuffle(performers.map((_, i) => i)), two = () => r.shuffle(line.map((_, i) => i)).slice(0, 2).sort();
      const kinds: (() => Clue)[] = [() => { const at = r.int(0, n - 1); return { is: 'at', a: line[at], at }; }];
      if (g.n >= 1) kinds.push(() => { const [i, j] = two(); return { is: 'left', a: line[i], b: line[j] }; });
      if (g.n >= 3) kinds.push(() => { const i = r.int(0, n - 2); return { is: 'next', a: line[i], b: line[i + 1] }; });
      const not = (): Clue => { const i = r.int(0, n - 1); return { is: 'notAt', a: line[i], at: (i + r.int(1, n - 1)) % n }; };
      if (g.n === 0) kinds.push(not);
      if (g.n >= 5) kinds.push(
        () => { const [i, j] = r.until(two, ([x, y]) => y - x > 1); return { is: 'apart', a: line[i], b: line[j] }; },
        () => { const m = r.int(1, n - 2); return { is: 'between', a: line[m], b: line[r.int(0, m - 1)], c: line[r.int(m + 1, n - 1)] }; },
        not,
      );
      let clues: Clue[] = [];
      for (let i = 0; i < 60 && fits(clues).length > 1; i++) clues.push(r.pick(kinds)());
      if (fits(clues).length !== 1) continue;
      // Leave out what isn't needed.
      for (const c of [...clues]) { const rest = clues.filter((k) => k !== c); if (rest.length && fits(rest).length === 1) clues = rest; }
      // On a phone the clues have to fit beside the podiums.
      if (clues.map((c) => text({ performers, hats: g.n >= 7 }, c)).join('').length > 190) continue;
      return { performers, clues, hats: g.n >= 7, answer: line };
    }
  },
  begin: (p) => p.performers.map(() => null),
  check: (p, s) => s.every((v) => v !== null) && p.clues.every((c) => holds(p, c, s as number[])),
  solve: (p) => p.answer,
  prompt: () => 'Put everyone on the right podium',
  say: (p) => p.clues.map((c) => text(p, c)),
  answer: (p) => p.answer.map((i) => p.performers[i][p.hats ? 'hat' : 'kind']).join(', '),
  given: (p, s) => s.map((i) => (i === null ? '–' : p.performers[i][p.hats ? 'hat' : 'kind'])).join(', '),
  ready: (_, s) => !s.includes(null),
  tries: 2,
  hint: (p, s) => { const k = p.clues.filter((c) => holds(p, c, s as number[])).length; return p.clues[0].is === 'size' ? `Look at who is ${p.clues[0].first}. One more try.` : `${k} of ${p.clues.length} clues ${k === 1 ? 'is' : 'are'} true. One more try.`; },
  View,
});
