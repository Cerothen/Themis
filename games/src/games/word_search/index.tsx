import { useRef, useState } from 'preact/hooks';
import { game, type ViewProps } from '../../kit/game';
import { haptic } from '../../kit/host';
import { cx, pointIn, Split, Svg, track } from '../../kit/ui';
import words from '../../kit/words.json';
import { GRADES } from '../../kit/grades';

/** A square of letters, row by row, with words hidden along lines of cells. */
interface Puzzle { size: number; letters: string; hidden: { word: string; cells: number[] }[] }
/** The cells of each word found. */
type State = Record<string, number[]>;

const ALPHABET = 'ABCDEFGHIJKLMNOPRSTUVWY';

/** The cells on a straight line between two, or null when there is none. */
function line(size: number, a: number, b: number): number[] | null {
  const dx = (b % size) - (a % size), dy = Math.floor(b / size) - Math.floor(a / size), n = Math.max(Math.abs(dx), Math.abs(dy));
  if (dx !== 0 && dy !== 0 && Math.abs(dx) !== Math.abs(dy)) return null;
  return Array.from({ length: n + 1 }, (_, i) => a + i * (Math.sign(dx) + Math.sign(dy) * size));
}

function View({ p, s, finish, set, live }: ViewProps<Puzzle, State>) {
  const board = useRef<SVGGElement>(null);
  const [first, setFirst] = useState<number | null>(null);
  const [last, setLast] = useState<number | null>(null);
  const u = 50, n = p.size;
  const cellAt = (e: PointerEvent) => {
    const { x, y } = pointIn(board.current!.ownerSVGElement!, e), cx = Math.floor(x / u), cy = Math.floor(y / u);
    return cx < 0 || cy < 0 || cx >= n || cy >= n ? null : cy * n + cx;
  };
  /** True when a and b are the ends of a word. */
  const pick = (a: number, b: number) => {
    const cells = line(n, a, b), text = cells?.map((c) => p.letters[c]).join('');
    const word = p.hidden.find((h) => h.word === text || h.word === [...(text ?? '')].reverse().join(''))?.word;
    if (!cells || !word || s[word]) return false;
    haptic('MEDIUM');
    const now = { ...s, [word]: cells };
    if (Object.keys(now).length === p.hidden.length) finish(now);
    else set(now);
    return true;
  };
  const down = (e: PointerEvent) => {
    const at = cellAt(e);
    if (!live || at === null) return;
    e.preventDefault();
    // The second of two taps, on the first and the last letter.
    if (first !== null && first !== at && pick(first, at)) { setFirst(null); return; }
    setFirst(at); setLast(at);
    let end = at;
    track(e, (m) => { end = cellAt(m) ?? end; setLast(end); }, () => {
      setLast(null);
      if (end !== at) { pick(at, end); setFirst(null); }
    });
  };
  const found = new Set(Object.values(s).flat()), marked = new Set(first === null ? [] : (last !== null && line(n, first, last)) || [first]);
  return (
    <Split board={
      <Svg w={n * u} h={n * u} label="Letters" onPointerDown={down}>
        <g ref={board}>
          {[...p.letters].map((ch, c) => (
            <g key={c}>
              <rect class="cell" x={(c % n) * u + 2} y={Math.floor(c / n) * u + 2} width={u - 4} height={u - 4} rx={8} fill={marked.has(c) ? '#ffc857' : found.has(c) ? '#2e6b3a' : 'var(--card)'} />
              <text x={(c % n) * u + u / 2} y={Math.floor(c / n) * u + u / 2} text-anchor="middle" dominant-baseline="central" font-size={27} font-weight={600} fill={marked.has(c) ? '#1b2333' : 'var(--text)'}>{ch}</text>
            </g>
          ))}
        </g>
      </Svg>
    }>
      <div class="tray words">{p.hidden.map(({ word }) => <span key={word} class={cx('chip', s[word] && 'done')}>{word}</span>)}</div>
    </Split>
  );
}

export default game<Puzzle, State>({
  make(r, g) {
    const n = g.n, size = n < 0 ? 5 : n === 0 ? 6 : n <= 2 ? 7 : n <= 5 ? 9 : 10;
    // Across and down first, then diagonal, then every way.
    const ways = [[1, 0], [0, 1], ...(n >= 3 ? [[1, 1]] : []), ...(n >= 6 ? [[-1, 0], [0, -1], [-1, -1], [-1, 1], [1, -1]] : [])];
    // This grade's words, then those of earlier grades: spelling lists have long words.
    const pool = GRADES.slice(0, n + 2).reverse().flatMap((k) => r.shuffle(words.grades[k].filter((w) => w.length >= 3 && w.length <= size - 2)).map((w) => w.toUpperCase()));
    const cells: string[] = Array(size * size).fill('');
    const hidden: Puzzle['hidden'] = [];
    for (const word of new Set(pool)) {
      if (hidden.length === (n <= 2 ? 3 : 4)) break;
      // One word inside another could be found twice.
      if (hidden.some((h) => h.word.includes(word) || word.includes(h.word))) continue;
      for (let i = 0; i < 100; i++) {
        const [dx, dy] = r.pick(ways), x = r.int(0, size - 1), y = r.int(0, size - 1), x1 = x + dx * (word.length - 1), y1 = y + dy * (word.length - 1);
        if (Math.min(x1, y1) < 0 || Math.max(x1, y1) >= size) continue;
        const at = [...word].map((_, k) => (y + dy * k) * size + x + dx * k);
        if (at.some((c, k) => cells[c] && cells[c] !== word[k])) continue;
        at.forEach((c, k) => { cells[c] = word[k]; });
        hidden.push({ word, cells: at });
        break;
      }
    }
    return { size, letters: cells.map((c) => c || r.pick([...ALPHABET])).join(''), hidden };
  },
  begin: () => ({}),
  check: (p, s) => p.hidden.every(({ word }) => { const t = s[word]?.map((c) => p.letters[c]).join(''); return t === word || t === [...word].reverse().join(''); }),
  solve: (p) => Object.fromEntries(p.hidden.map((h) => [h.word, h.cells])),
  prompt: () => 'Find the hidden words',
  answer: (p) => p.hidden.map((h) => h.word).join(', '),
  given: (_, s) => Object.keys(s).join(', ') || '–',
  help: () => 'Slide over a word, or tap its first and last letter',
  View,
});
