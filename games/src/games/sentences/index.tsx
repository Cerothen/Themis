import type { ComponentChildren } from 'preact';
import { game, type ViewProps } from '../../kit/game';
import { Read, useWord } from '../../kit/read';
import { Button, cx } from '../../kit/ui';
import bank from './sentences.json';

/** Words, and between them switches with the number of the right choice. */
interface Puzzle { skill: string; parts: (string | { choices: string[]; right: number })[]; early: boolean }
type State = (number | null)[];

const switches = (p: Puzzle) => p.parts.flatMap((x) => (typeof x === 'string' ? [] : [x]));
/** The sentence with a text for each switch. */
function sentence(p: Puzzle, pick: (choices: string[], right: number, k: number) => string) {
  let k = 0;
  return p.parts.map((x) => (typeof x === 'string' ? x : pick(x.choices, x.right, k++))).join('');
}
const mark = (t: string) => t.trim() || '␣';

/** What is read aloud. Up to grade 1 it is about sounds, so there it is the right sentence. */
const script = (p: Puzzle) => sentence(p, (c, right) => (p.early ? c[right] : ' … '));

/** A switch, lit while its word is read. */
function Switch({ of, word, children }: { of: string; word: number; children: ComponentChildren }) {
  return <span class={cx('switch', useWord(of, word) && 'said')}>{children}</span>;
}

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  const of = script(p), texts = p.parts.map((x) => (typeof x === 'string' ? x : p.early ? x.choices[x.right] : ' … '));
  /** How many words of the script come before a part. */
  const before = (i: number) => (texts.slice(0, i).join('') + (/^\s*/.exec(texts[i]) ?? [''])[0]).split(/\s+/).length - 1 - (/^\s/.test(texts[i]) ? 1 : 0);
  let k = -1;
  return (
    <div class="sentence">
      {p.parts.map((x, i) => {
        if (typeof x === 'string') return <span key={i}><Read text={x} of={of} from={before(i)} /></span>;
        const at = ++k;
        return (
          <Switch key={i} of={of} word={before(i) + (p.early ? 0 : 1)}>
            {x.choices.map((c, j) => <Button key={j} kind={s[at] === j ? (live ? 'on' : j === x.right ? 'go' : 'wrong') : undefined} onTap={() => set((old) => old.map((v, m) => (m === at ? j : v)))}>{mark(c)}</Button>)}
          </Switch>
        );
      })}
    </div>
  );
}

/** Set the switches so that the sentence is right. */
export default game<Puzzle, State>({
  make(r, g) {
    const { skill, sentences } = bank.grades[g.key];
    // "I [see|sea] a dog": text, choices, text, …
    const parts = r.pick(sentences).split(/\[([^\]]+)\]/).map((t, i) => {
      if (i % 2 === 0) return t;
      const all = t.split('|'), choices = r.shuffle(all);
      return { choices, right: choices.indexOf(all[0]) };
    }).filter((x) => x !== '');
    return { skill, parts, early: g.n <= 1 };
  },
  begin: (p) => switches(p).map(() => null),
  check: (p, s) => switches(p).every((x, i) => s[i] === x.right),
  solve: (p) => switches(p).map((x) => x.right),
  prompt: (p) => `Make the sentence right (${p.skill})`,
  say: script,
  answer: (p) => sentence(p, (c, right) => c[right]),
  given: (p, s) => sentence(p, (c, _, k) => (s[k] === null ? '…' : c[s[k]!])),
  ready: (_, s) => !s.includes(null),
  View,
});
