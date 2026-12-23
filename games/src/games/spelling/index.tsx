import type { ViewProps } from '../../kit/game';
import { Button, Hear } from '../../kit/ui';
import { game } from '../../kit/game';
import { misspellings } from '../../kit/spelling';
import words from '../../kit/words.json';

interface Puzzle { word: string; choices: string[] }

function View({ p, s, finish, live }: ViewProps<Puzzle, string>) {
  return (
    <>
      <Hear word={p.word} />
      <div class="choices words">{p.choices.map((c) => <Button key={c} kind={!live && c === s ? 'on' : undefined} onTap={() => finish(c)}>{c}</Button>)}</div>
    </>
  );
}

/** Hear a word and pick its right spelling. */
export default game<Puzzle, string>({
  make(r, g) {
    const word = r.deal(words.grades[g.key]);
    return { word, choices: r.shuffle([word, ...misspellings(word, 3, r)]) };
  },
  begin: () => '',
  check: (p, s) => s === p.word,
  solve: (p) => p.word,
  prompt: () => 'Which spelling is right?',
  say: (p) => p.word,
  answer: (p) => p.word,
  given: (_, s) => s,
  audio: true,
  View,
});
