import { useEffect } from 'preact/hooks';
import { useRun } from '../../kit/animate';
import { game, type ViewProps } from '../../kit/game';
import type { Rng } from '../../kit/rng';
import { Button, cx, Drag, Split, Svg } from '../../kit/ui';

type Style = 'cups' | 'halves' | 'quarters' | 'ml' | 'fractions' | 'litres' | 'ratio' | 'percent' | 'units';
interface Beaker { parts: number; liquid: 0 | 1; unit?: string }
/** Amounts are whole parts of size: millilitres, or how many parts make one. */
interface Puzzle { style: Style; size: number; capacity: number; target: number; beakers: Beaker[]; ratio?: [number, number]; most?: number; /** What is brewed. */ name: string; pours: number[]; /** The flask fills while the child adds, instead of only at the end. */ see?: boolean }

const BREWS = ['a giggle', 'a jumping', 'a rainbow', 'an invisible', 'a flying', 'a sleepy', 'a dragon', 'a unicorn', 'a super speed', 'a bubble', 'a thunder', 'a moonlight', 'a pirate', 'a slime', 'a snowball', 'a tickle', 'a robot', 'a dinosaur', 'a growing', 'a shrinking', 'a glowing', 'a mermaid', 'a rocket', 'a hiccup', 'a singing', 'a wizard', 'a monster', 'a volcano', 'a sparkle', 'a time travel'];
const INK = ['#c04a6b', '#4a7fd0'];
const gcd = (a: number, b: number): number => (b ? gcd(b, a % b) : a);
function fraction(n: number, d: number): string {
  const whole = Math.floor(n / d), rest = n % d, k = gcd(rest, d);
  return rest ? `${whole || ''}${whole ? ' ' : ''}${rest / k}/${d / k}` : String(whole);
}
const dec = (v: number) => String(Number(v.toFixed(3)));
function label(p: Pick<Puzzle, 'style' | 'size'>, parts: number, unit = 'mL'): string {
  switch (p.style) {
    case 'cups': case 'ratio': return `${parts} ${parts === 1 ? 'cup' : 'cups'}`;
    case 'halves': return parts === 1 ? '½' : `${parts >> 1}${parts % 2 ? '½' : ''}`;
    case 'quarters': case 'fractions': return fraction(parts, p.size);
    case 'litres': return `${dec(parts / p.size)} L`;
    default: { const ml = parts * p.size; return unit === 'L' ? `${dec(ml / 1000)} L` : unit === 'cL' ? `${dec(ml / 10)} cL` : `${ml} mL`; }
  }
}
const poured = (p: Puzzle, s: number[], liquid?: 0 | 1) => s.reduce((t, i) => t + (liquid === undefined || p.beakers[i].liquid === liquid ? p.beakers[i].parts : 0), 0);
type End = 'exact' | 'under' | 'over' | 'mix' | 'many';
function result(p: Puzzle, s: number[]): End {
  const t = poured(p, s);
  if (t !== p.target) return t > p.target ? 'over' : 'under';
  if (p.ratio && poured(p, s, 0) * p.ratio[1] !== poured(p, s, 1) * p.ratio[0]) return 'mix';
  return p.most && s.length > p.most ? 'many' : 'exact';
}
/** The fewest pours that reach an amount exactly. */
function fewest(target: number, sizes: number[]): number[] | null {
  const best: (number[] | null)[] = [[]];
  for (let t = 1; t <= target; t++) best[t] = sizes.reduce<number[] | null>((b, z, i) => { const from = z <= t ? best[t - z] : null; return from && (!b || from.length + 1 < b.length) ? [...from, i] : b; }, null);
  return best[target];
}

function View({ p, s, set, finish, live, prefs }: ViewProps<Puzzle, number[]>) {
  const { at, started, run, reset } = useRun(live, prefs.reducedMotion);
  useEffect(() => { if (live) reset(); }, [s]);
  const busy = !live || started, H = 230, unit = H / p.capacity;
  const shown = p.see && live && !started ? s.length : at, add = (i: number) => { if (!busy && s.length < (p.most ?? 14)) set((old) => [...old, i]); };
  let level = 0;
  const layers = s.map((i, k) => {
    const part = Math.max(0, Math.min(1, shown - k)), h = Math.max(0, Math.min(p.beakers[i].parts * part, p.capacity - level)) * unit, y = 270 - level * unit - h;
    level += p.beakers[i].parts * part;
    return <rect key={k} x={62} y={y} width={176} height={h} class={cx(p.see && 'poured')} style={{ transformOrigin: `150px ${y + h}px` }} fill={INK[p.beakers[i].liquid]} />;
  });
  const line = 270 - p.target * unit, over = level > p.capacity;
  return (
    <Split board={
      <Svg w={300} h={290} label="A flask" data-drop="flask">
        <rect width={300} height={290} fill="transparent" />
        <g>{layers}</g>
        {level > 0 && [0, 1, 2, 3].map((i) => <circle key={i} class={`bubble in${i * 2}`} cx={86 + i * 43} cy={262} r={4 + (i % 2) * 2} fill="#fff" opacity={0.45} style={{ '--up': `${-Math.min(level, p.capacity) * unit + 14}px` }} />)}
        {p.see && Array.from({ length: p.capacity }, (_, i) => <line key={i} x1={62} x2={(i + 1) % p.size ? 78 : 92} y1={270 - (i + 1) * unit} y2={270 - (i + 1) * unit} stroke="#b0bec5" stroke-width={3} />)}
        <path d="M62 30 V260 Q62 272 74 272 H226 Q238 272 238 260 V30" fill="none" stroke="#b0bec5" stroke-width={6} stroke-linecap="round" />
        {over && <text x={150} y={24} text-anchor="middle" font-size={26}>💦</text>}
        <line x1={50} x2={250} y1={line} y2={line} stroke="#ffc857" stroke-width={5} stroke-dasharray="12 7" />
        <text x={150} y={Math.max(20, line - 12)} text-anchor="middle" font-size={22} font-weight={700} fill="#ffc857">{label(p, p.target)}</text>
      </Svg>
    }>
      <div class="program">{s.map((b, k) => <button type="button" key={k} class="block" style={{ background: INK[p.beakers[b].liquid], color: '#fff' }} disabled={busy} aria-label="Take back" onClick={() => set((old) => old.filter((_, j) => j !== k))}>{label(p, p.beakers[b].parts, p.beakers[b].unit)}</button>)}{!s.length && 'Your pours'}</div>
      {p.most && <p class="count">{s.length} of {p.most} pours</p>}
      <div class="row blocks">{p.beakers.map((b, i) => <Drag key={i} kind="btn" disabled={busy || s.length >= (p.most ?? 14)} onTap={() => add(i)} onDrop={() => add(i)}><span style={{ color: b.liquid ? '#8fb8ff' : '#ff8fb1' }}>🧪</span> &nbsp;{label(p, b.parts, b.unit)}</Drag>)}</div>
      {live && <Button kind="go wide" disabled={busy || !s.length} onTap={() => p.see ? finish(s) : run(s.length, s.length * 500, () => { finish(s); setTimeout(reset, 1200); })}>{p.see ? 'Check' : 'Pour'}</Button>}
    </Split>
  );
}

const of = (...parts: number[]): Beaker[] => parts.map((n) => ({ parts: n, liquid: 0 }));
const mix = (a: number[], b: number[]): Beaker[] => [...a.map((n): Beaker => ({ parts: n, liquid: 0 })), ...b.map((n): Beaker => ({ parts: n, liquid: 1 }))];

function make(r: Rng, n: number): Omit<Puzzle, 'pours' | 'name'> {
  if (n === -1) return { see: true, style: 'cups', size: 1, capacity: 7, target: r.dealt(1, 6), beakers: of(1, 2) };
  if (n === 0) return { see: true, style: 'halves', size: 2, capacity: 8, target: r.dealt(1, 7), beakers: of(1, 2) };
  if (n === 1) return { style: 'cups', size: 1, capacity: 12, target: r.dealt(3, 11), beakers: of(1, 2, 5), most: 0 };
  if (n === 2) return { style: 'quarters', size: 4, capacity: 14, target: r.dealt(3, 13), beakers: of(2, 1), most: 0 };
  if (n === 3) return { style: 'ml', size: 50, capacity: 44, target: r.dealt(6, 40), beakers: of(2, 5, 10), most: 0 };
  if (n === 4) {
    const sizes = r.shuffle([12, 8, 6, 4, 3]).slice(0, 3).sort((a, b) => b - a);
    return { style: 'fractions', size: 24, capacity: 30, target: r.until(() => Array.from({ length: r.int(2, 3) }, () => r.pick(sizes)).reduce((a, b) => a + b, 0), (t) => t <= 24), beakers: of(...sizes) };
  }
  if (n === 5) return { style: 'litres', size: 20, capacity: 66, target: r.dealt(4, 60), beakers: of(2, 5, 10), most: 0 };
  if (n === 6) {
    const [a, b] = r.pick([[1, 2], [2, 1], [2, 3], [3, 2], [1, 3], [3, 1], [1, 4], [4, 1], [3, 4], [4, 3], [1, 5], [5, 1], [2, 5], [5, 2]] as [number, number][]), k = r.int(1, Math.floor(12 / (a + b)));
    return { style: 'ratio', size: 1, capacity: 14, target: k * (a + b), beakers: mix([1, 2], [1, 2]), ratio: [a, b] };
  }
  if (n === 7) {
    const [total, pct] = r.pick([250, 500, 750, 1000].flatMap((ml) => [10, 15, 20, 25, 30, 35, 40, 45, 50, 60, 70, 75, 80].map((of) => [ml, of])).filter(([ml, of]) => (ml * of) % 5000 === 0)), parts = total / 50, juice = (parts * pct) / 100;
    return { style: 'percent', size: 50, capacity: parts + 4, target: parts, beakers: mix([1, 2], [2, 5]), ratio: [juice, parts - juice] };
  }
  return { style: 'units', size: 10, capacity: 150, target: r.dealt(6, 29) * 5, beakers: [[25, 'L'], [5, 'cL'], [15, 'mL'], [10, 'L']].map(([parts, unit]) => ({ parts, liquid: 0, unit }) as Beaker), most: 0 };
}

/** Pour beakers so that the flask is filled exactly to the line. */
export default game<Puzzle, number[]>({
  make(r, g) {
    const name = r.deal(BREWS);
    for (;;) {
      const p = make(r, g.n), sizes = p.beakers.map((b) => b.parts);
      let pours: number[] | null;
      if (p.ratio) {
        const k = p.target / (p.ratio[0] + p.ratio[1]), one = (liquid: 0 | 1, amount: number) => { const mine = p.beakers.flatMap((b, i) => (b.liquid === liquid ? [i] : [])); return fewest(amount, mine.map((i) => sizes[i]))?.map((i) => mine[i]) ?? null; };
        const a = one(0, k * p.ratio[0]), b = one(1, k * p.ratio[1]);
        pours = a && b && [...a, ...b];
      } else pours = fewest(p.target, sizes);
      if (pours) return { ...p, name, pours, most: p.most === undefined ? undefined : pours.length + 1 };
    }
  },
  begin: () => [],
  check: (p, s) => result(p, s) === 'exact',
  solve: (p) => p.pours,
  prompt(p) {
    const t = label(p, p.target), most = p.most ? ` in at most ${p.most} pours` : '';
    if (p.style === 'ratio') return `Brew ${t} of ${p.name} potion: ${p.ratio![0]} red for every ${p.ratio![1]} blue`;
    if (p.style === 'percent') return `Make ${t} of ${p.name} drink that is ${(p.ratio![0] * 100) / p.target}% juice (red) and the rest water (blue)`;
    if (p.style === 'halves') return `Fill the flask to ${t} ${p.target <= 2 ? 'cup' : 'cups'} for ${p.name} potion`;
    if (p.style === 'fractions') return `Fill the flask to ${t} of a litre for ${p.name} potion`;
    if (p.style === 'quarters') return `Pour exactly ${t} ${p.target <= 4 ? 'cup' : 'cups'} for ${p.name} potion${most}`;
    return `Pour exactly ${t} for ${p.name} potion${most}`;
  },
  answer: (p) => p.pours.map((i) => label(p, p.beakers[i].parts, p.beakers[i].unit)).join(' + '),
  given: (p, s) => s.map((i) => label(p, p.beakers[i].parts, p.beakers[i].unit)).join(' + ') || '–',
  calculator: true,
  tries: 3,
  help: (p) => (p.see ? 'Pour beakers into the flask up to the yellow line' : 'Tap beakers to line up your pours'),
  hint: (p, s) => ({ exact: '', under: 'Not enough.', over: 'Too much.', mix: 'The right amount, but the wrong mix.', many: 'The right amount, but too many pours.' })[result(p, s)] + ' Change it and try again.',
  View,
});
