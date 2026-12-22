import type { Rng } from '../../kit/rng';
import { game, type ViewProps } from '../../kit/game';
import { Drag } from '../../kit/ui';

/** Canadian money in cents. For making change there is a price and what was paid. */
interface Puzzle { target: number; money: number[]; price?: number; paid?: number; most?: number }

const COINS = [5, 10, 25, 100, 200], ALL = [...COINS, 500, 1000, 2000];
const MAX = 30;
const cents = (c: number) => (c < 100 ? `${c}¢` : `$${(c / 100).toFixed(2)}`);
const total = (s: number[]) => s.reduce((a, b) => a + b, 0);

/** The fewest pieces for an amount; taking the biggest first always works with this money. */
function fewest(amount: number, money: number[]): number[] {
  const out: number[] = [];
  for (const m of [...money].sort((a, b) => b - a)) while (amount >= m) { out.push(m); amount -= m; }
  return out;
}

function change(r: Rng, min: number, max: number, money: number[]): Puzzle {
  const price = r.int(min / 5, max / 5) * 5;
  const paid = [100, 200, 500, 1000, 2000, 5000, 10000].find((v) => v > price)!;
  return { target: paid - price, money, price, paid };
}

const LOOK: Record<number, [string, string, number]> = { 5: ['#cfd8dc', '#90a4ae', 25], 10: ['#cfd8dc', '#90a4ae', 21], 25: ['#cfd8dc', '#90a4ae', 28], 100: ['#e6b84c', '#b8860b', 30], 200: ['#e6b84c', '#cfd8dc', 32], 500: ['#6fa8dc', '#3d6fa3', 0], 1000: ['#b085d6', '#7a4fa3', 0], 2000: ['#8bd17c', '#4e8f41', 0] };

function Money({ value }: { value: number }) {
  const [fill, rim, r] = LOOK[value];
  const text = <text x="50%" y="50%" text-anchor="middle" dominant-baseline="central" font-size={r ? 17 : 22} font-weight={700} fill="#1b2333">{cents(value).replace('.00', '')}</text>;
  return r
    ? <svg class="money" viewBox="0 0 66 66" aria-label={cents(value)}><circle cx={33} cy={33} r={r - 2} fill={fill} stroke={rim} stroke-width={value === 200 ? 7 : 4} />{text}</svg>
    : <svg class="money" viewBox="0 0 116 66" aria-label={cents(value)}><rect x={3} y={6} width={110} height={54} rx={7} fill={fill} stroke={rim} stroke-width={4} />{text}</svg>;
}

function View({ p, s, set, live }: ViewProps<Puzzle, number[]>) {
  const add = (v: number) => set((old) => (old.length < MAX ? [...old, v] : old));
  return (
    <>
      <div class="vault" data-drop="vault" style={{ '--m': `${s.length <= 10 ? 52 : s.length <= 18 ? 42 : 32}px` }}>
        {s.length === 0 && 'Vault'}
        {s.map((v, i) => <button type="button" key={i} class="coin" aria-label={`Take out ${cents(v)}`} onClick={() => set((old) => old.filter((_, k) => k !== i))}><Money value={v} /></button>)}
      </div>
      <div class="tray">{p.money.map((v) => <Drag key={v} disabled={!live} label={cents(v)} onDrop={() => add(v)} onTap={() => add(v)}><Money value={v} /></Drag>)}</div>
    </>
  );
}

export default game<Puzzle, number[]>({
  make(r, g) {
    const n = g.n;
    if (n <= 1) return { target: r.int(2, n === 1 ? 10 : 8) * 5, money: n === 1 ? [5, 10, 25] : [5, 10] };
    if (n <= 3) return n === 3 && r.bool() ? change(r, 50, 495, COINS) : { target: r.int(5, 60) * 5, money: COINS };
    if (n <= 6) return r.bool() ? change(r, 100, 4995, ALL) : { target: r.int(40, 2000) * 5, money: ALL };
    const target = r.int(100, 4000) * 5;
    return { target, money: ALL, most: fewest(target, ALL).length };
  },
  begin: () => [],
  check: (p, s) => total(s) === p.target && (!p.most || s.length <= p.most),
  solve: (p) => fewest(p.target, p.money),
  prompt: (p) => (p.price ? `Something costs ${cents(p.price)}. You get ${cents(p.paid!)}. Give the change.` : `Put ${cents(p.target)} in the vault${p.most ? ` with at most ${p.most} pieces` : ''}`),
  answer: (p) => `${cents(p.target)}: ${fewest(p.target, p.money).map(cents).join(' + ')}`,
  given: (_, s) => `${cents(total(s))} in ${s.length} ${s.length === 1 ? 'piece' : 'pieces'}`,
  ready: (_, s) => s.length > 0,
  calculator: true,
  tries: 2,
  help: () => 'Drag money into the vault. Tap it to take it out.',
  hint: (p, s) => {
    const have = total(s);
    return have === p.target ? `The right amount, but use at most ${p.most} pieces.` : `${have > p.target ? 'Too much' : 'Not enough'}: that is ${cents(have)}. One more try.`;
  },
  View,
});
