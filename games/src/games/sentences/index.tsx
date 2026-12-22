import { game, type ViewProps } from '../../kit/game';
import { Button } from '../../kit/ui';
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

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  let k = -1;
  return (
    <div class="sentence">
      {p.parts.map((x, i) => {
        if (typeof x === 'string') return <span key={i}>{x}</span>;
        const at = ++k;
        return (
          <span key={i} class="switch">
            {x.choices.map((c, j) => <Button key={j} kind={s[at] === j ? (live ? 'on' : j === x.right ? 'go' : 'wrong') : undefined} onTap={() => set((old) => old.map((v, m) => (m === at ? j : v)))}>{mark(c)}</Button>)}
          </span>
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
  // Up to grade 1 it is about sounds, so the right sentence is read out.
  say: (p) => (p.early ? sentence(p, (c, right) => c[right]) : sentence(p, () => ' … ')),
  answer: (p) => sentence(p, (c, right) => c[right]),
  given: (p, s) => sentence(p, (c, _, k) => (s[k] === null ? '…' : c[s[k]!])),
  ready: (_, s) => !s.includes(null),
  View,
});
