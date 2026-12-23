import { Fragment } from 'preact';
import { game, type ViewProps } from '../../kit/game';
import { cx, Drag } from '../../kit/ui';
import file from './chains.json';

type Organism = string[];
/** tray holds the chain's organisms and some that don't belong, by [picture, name]. */
interface Puzzle { habitat: string; chain: Organism[]; tray: Organism[]; roles: boolean }
/** The name in each place of the chain. */
type State = (string | null)[];

const { $comment: _, ...HABITATS } = file as unknown as Record<string, Organism[][]>;
/** Habitats with much of the same life: what lives in one could belong in the other. */
const ALIKE = [['forest', 'meadow', 'farm'], ['ocean', 'Arctic'], ['savanna', 'desert']];
const EATERS = ['primary', 'secondary', 'tertiary'];
const role = (p: Puzzle, i: number) => (i === 0 ? 'producer' : i === p.chain.length - 1 ? 'top consumer' : `${EATERS[i - 1]} consumer`);
const names = (p: Puzzle) => p.chain.map(([, name]) => name);

function View({ p, s, set, live }: ViewProps<Puzzle, State>) {
  const right = names(p), picture = (name: string) => p.tray.find(([, n]) => n === name)![0];
  const put = (name: string, at: number) => set((old) => { const from = old.indexOf(name); return old.map((v, i) => (i === at ? name : i === from ? old[at] : v)); });
  const show = (name: string) => <span class="organism"><b>{picture(name)}</b>{name}</span>;
  return (
    <>
      <div class="chain">
        {s.map((name, i) => (
          <Fragment key={i}>
            {i > 0 && <span class="arrow">➜</span>}
            <div class="link">
              <div class={cx('place', !live && name !== null && (name === right[i] ? 'right' : 'wrong'))} data-drop={i}>
                {name !== null && <Drag disabled={!live} label={name} onDrop={(d) => put(name, Number(d))} onTap={() => set((old) => old.map((v, k) => (k === i ? null : v)))}>{show(name)}</Drag>}
              </div>
              <small>{p.roles ? role(p, i) : i === 0 ? 'is eaten by' : i === s.length - 1 ? 'top eater' : 'is eaten by'}</small>
            </div>
          </Fragment>
        ))}
      </div>
      <div class="tray">{p.tray.map(([, name]) => !s.includes(name) && <Drag key={name} disabled={!live} label={name} onDrop={(d) => put(name, Number(d))} onTap={() => { const at = s.indexOf(null); if (at >= 0) put(name, at); }}>{show(name)}</Drag>)}</div>
    </>
  );
}

/** Put living things in the order of who eats whom. */
export default game<Puzzle, State>({
  make(r, g) {
    const [length, others] = g.n < 0 ? [2, 0] : g.n === 0 ? [2, 1] : g.n <= 2 ? [3, 1] : g.n === 3 ? [3, 2] : g.n <= 5 ? [4, 2] : [5, 2];
    const [habitat, full] = r.deal(Object.entries(HABITATS).flatMap(([h, all]) => all.filter((c) => c.length >= length).map((c) => [h, c] as const)));
    // The first links of a chain are a chain too.
    const chain = full.slice(0, length), here = HABITATS[habitat].flat(), seen = new Set(here.map(([, n]) => n)), pictures = new Set(chain.map(([i]) => i));
    const alike = ALIKE.find((a) => a.includes(habitat)) ?? [];
    const strangers = r.shuffle(Object.entries(HABITATS).filter(([h]) => !alike.includes(h)).flatMap(([, all]) => all.flat())).filter(([icon, name]) => !seen.has(name) && !pictures.has(icon) && !!seen.add(name) && !!pictures.add(icon)).slice(0, others);
    return { habitat, chain, tray: r.shuffle([...chain, ...strangers]), roles: g.n >= 6 };
  },
  begin: (p) => p.chain.map(() => null),
  check: (p, s) => String(s) === String(names(p)),
  solve: names,
  prompt: (p) => `Build the ${p.habitat} food chain: who is eaten by whom?`,
  answer: (p) => names(p).join(' ➜ '),
  given: (_, s) => s.map((n) => n ?? '–').join(' ➜ '),
  ready: (_, s) => !s.includes(null),
  tries: 2,
  help: (p) => (p.tray.length > p.chain.length ? 'Start with the plant. Not everything belongs here.' : 'Start with the plant'),
  hint(p, s) { const right = names(p), k = s.filter((n, i) => n === right[i]).length; return `${k} of ${s.length} ${k === 1 ? 'is' : 'are'} in the right place. One more try.`; },
  View,
});
