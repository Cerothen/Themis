import { game, type ViewProps } from '../../kit/game';
import { Drag, Hear } from '../../kit/ui';
import words from '../../kit/words.json';

interface Puzzle { word: string; tiles: string[] }
/** For each letter of the word, the tile put there. */
type State = (number | null)[];

/** Longer words have too many tiles for a phone. */
const LONGEST = 11;
/** Vowels and common consonants, easy to take for one another. */
const DECOYS = [...'aeioulnrstdmcbhp'];
const built = (p: Puzzle, s: State) => s.map((t) => (t === null ? '_' : p.tiles[t])).join('');

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  const put = (tile: number, slot: number) => set((old) => old.map((t, i) => (i === slot ? tile : t === tile ? null : t)));
  const tap = (tile: number) => { const free = s.indexOf(null); if (free >= 0) put(tile, free); };
  return (
    <div class="forge">
      <Hear word={p.word} />
      <div class="tray slots">
        {s.map((t, i) => <button type="button" key={i} class="slot" data-drop={i} aria-label={`Letter ${i + 1}`} style={!live ? { borderColor: t !== null && p.tiles[t] === p.word[i] ? '#8bd17c' : '#ff8a80' } : undefined} onClick={() => set((old) => old.map((v, k) => (k === i ? null : v)))}>{t !== null && p.tiles[t]}</button>)}
      </div>
      <div class="tray slots">
        {p.tiles.map((ch, i) => s.includes(i) ? <span key={i} class="slot used" /> : <Drag key={i} disabled={!live} onDrop={(d) => put(i, Number(d))} onTap={() => tap(i)}><span class="slot tile">{ch}</span></Drag>)}
      </div>
    </div>
  );
}

/** Hear a word and build it from letter tiles. */
export default game<Puzzle, State>({
  make(r, g) {
    const word = r.deal(words.grades[g.key].filter((w) => w.length <= LONGEST)).toLowerCase(), n = g.n;
    const extra = Array.from({ length: n <= 0 ? 0 : n === 1 ? 1 : n <= 6 ? 2 : 3 }, () => r.pick(DECOYS));
    return { word, tiles: r.mix([...word, ...extra]) };
  },
  begin: (p) => [...p.word].map(() => null),
  check: (p, s) => built(p, s) === p.word,
  solve(p) {
    const left = p.tiles.map((ch, i) => [ch, i] as const);
    return [...p.word].map((ch) => left.splice(left.findIndex(([c]) => c === ch), 1)[0][1]);
  },
  prompt: () => 'Build the word you hear',
  say: (p) => p.word,
  answer: (p) => p.word,
  given: built,
  ready: (_, s) => !s.includes(null),
  audio: true,
  tries: 2,
  help: () => 'Tap the letters in order, or drag them',
  hint: (p, s) => { const k = s.filter((t, i) => t !== null && p.tiles[t] === p.word[i]).length; return `${k} ${k === 1 ? 'letter is' : 'letters are'} in the right place. One more try.`; },
  View,
});
