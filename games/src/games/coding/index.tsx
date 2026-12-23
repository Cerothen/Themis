import { useEffect } from 'preact/hooks';
import { useRun } from '../../kit/animate';
import { game, type ViewProps } from '../../kit/game';
import { Button, Split, Svg } from '../../kit/ui';

/** Forward, left, right, or how often to do the next block. */
type Block = 'F' | 'L' | 'R' | '2' | '3' | '4' | '5';
/** Directions clockwise from east. */
const STEP = [[1, 0], [0, 1], [-1, 0], [0, -1]];
interface Puzzle { size: number; start: number; facing: number; battery: number; walls: number[]; most: number; palette: Block[]; solution: Block[] }
interface Run { trail: [cell: number, dir: number][]; end: 'reached' | 'crashed' | 'short' }

const NAMES: Record<Block, string> = { F: 'Forward', L: 'Turn left', R: 'Turn right', 2: '2 times', 3: '3 times', 4: '4 times', 5: '5 times' };
const ICONS: Record<Block, string> = { F: '⬆', L: '↰', R: '↱', 2: '2×', 3: '3×', 4: '4×', 5: '5×' };
const isRepeat = (b: Block) => b >= '2' && b <= '5';

function next(size: number, cell: number, dir: number): number | null {
  const x = (cell % size) + STEP[dir][0], y = Math.floor(cell / size) + STEP[dir][1];
  return x < 0 || y < 0 || x >= size || y >= size ? null : y * size + x;
}

/** Drives the robot; the trail has one entry per step or turn. */
function drive(p: Puzzle, program: Block[]): Run {
  let cell = p.start, dir = p.facing;
  const trail: Run['trail'] = [[cell, dir]];
  for (let i = 0; i < program.length; i++) {
    let b = program[i], times = 1;
    if (isRepeat(b)) {
      times = Number(b);
      b = program[++i];
      if (!b || isRepeat(b)) { i--; continue; }
    }
    for (let k = 0; k < times; k++) {
      if (b === 'F') {
        const to = next(p.size, cell, dir);
        if (to === null || p.walls.includes(to)) return { trail, end: 'crashed' };
        cell = to;
      } else dir = (dir + (b === 'R' ? 1 : 3)) % 4;
      trail.push([cell, dir]);
      if (cell === p.battery) return { trail, end: 'reached' };
    }
  }
  return { trail, end: 'short' };
}

const text = (program: Block[]) => program.map((b) => (isRepeat(b) ? `${b}×` : `${b} `)).join('').trim();

function View({ p, s, set, finish, live, prefs }: ViewProps<Puzzle, Block[]>) {
  const { at, started, run, reset } = useRun(live, prefs.reducedMotion);
  const { trail } = drive(p, s), u = 60, busy = !live || started;
  const i = Math.min(trail.length - 1, Math.floor(at)), [cell] = trail[i];
  // Turns go the short way round.
  const angle = trail.slice(1, i + 1).reduce((a, [, d], k) => a + (((d - trail[k][1] + 5) % 4) - 1) * 90, p.facing * 90);
  useEffect(() => { if (live) reset(); }, [s]);
  const go = () => run(trail.length, trail.length * 330, () => { finish(s); setTimeout(reset, 1200); });
  const mid = (c: number) => [(c % p.size) * u + u / 2, Math.floor(c / p.size) * u + u / 2];
  return (
    <Split board={
      <Svg w={p.size * u} h={p.size * u} label={`A robot on a grid of ${p.size} by ${p.size}`}>
        {Array.from({ length: p.size * p.size }, (_, c) => <rect key={c} x={(c % p.size) * u + 2} y={Math.floor(c / p.size) * u + 2} width={u - 4} height={u - 4} rx={8} fill={p.walls.includes(c) ? '#6b4a3a' : 'var(--card)'} />)}
        <polyline points={trail.slice(0, i + 1).map(([c]) => mid(c).join(',')).join(' ')} fill="none" stroke="#8fb8ff" stroke-width={6} stroke-linejoin="round" opacity={0.6} />
        <text x={mid(p.battery)[0]} y={mid(p.battery)[1]} text-anchor="middle" dominant-baseline="central" font-size={38}>🔋</text>
        <g class="robot" style={{ transform: `translate(${mid(cell)[0]}px, ${mid(cell)[1]}px) rotate(${angle}deg)` }}>
          <rect x={-20} y={-19} width={34} height={38} rx={8} fill="#8bd17c" /><path d="M12 -13 L27 0 L12 13 Z" fill="#ffc857" /><circle cx={2} cy={-8} r={4} fill="#1b2333" /><circle cx={2} cy={8} r={4} fill="#1b2333" />
        </g>
      </Svg>
    }>
      <div class="program">{s.map((b, k) => <button type="button" key={k} class={isRepeat(b) ? 'block repeat' : 'block'} aria-label={`Remove ${NAMES[b]}`} disabled={busy} onClick={() => set((old) => old.filter((_, j) => j !== k))}>{ICONS[b]}</button>)}{!s.length && 'Your program'}</div>
      <p class="count">{s.length} of {p.most} blocks</p>
      <div class="row blocks">{p.palette.map((b) => <Button key={b} kind={isRepeat(b) ? 'soft' : undefined} label={NAMES[b]} disabled={busy || s.length >= p.most} onTap={() => set((old) => [...old, b])}><span class="big">{ICONS[b]}</span></Button>)}</div>
      {live && <Button kind="go wide" disabled={busy || !s.length} onTap={go}>Go</Button>}
    </Split>
  );
}

/** Program a robot to drive to its battery. */
export default game<Puzzle, Block[]>({
  make(r, g) {
    const n = g.n, size = n <= 3 ? 5 : n <= 6 ? 6 : 7, turns = n <= 0 ? 0 : n <= 3 ? 1 : n <= 6 ? 2 : 3;
    const loops = n >= 2, longest = Math.min(size - 1, 5);
    // The battery is well away from the robot, also when the way there bends back.
    const far = n <= 0 ? 3 : size - 1, apart = (a: number, b: number) => Math.abs((a % size) - (b % size)) + Math.abs(Math.floor(a / size) - Math.floor(b / size));
    for (;;) {
      const start = r.int(0, size * size - 1), facing = r.int(0, 3), path = [start], solution: Block[] = [];
      let dir = facing, stuck = false;
      for (let leg = 0; leg <= turns && !stuck; leg++) {
        if (leg) { const right = r.bool(); dir = (dir + (right ? 1 : 3)) % 4; solution.push(right ? 'R' : 'L'); }
        const room: number[] = [];
        for (let c = next(size, path[path.length - 1], dir); c !== null && !path.includes(c); c = next(size, c, dir)) room.push(c);
        if (!room.length) { stuck = true; break; }
        const len = r.int(1, Math.min(room.length, longest));
        path.push(...room.slice(0, len));
        if (loops && len > 1) solution.push(String(len) as Block, 'F');
        else solution.push(...Array<Block>(len).fill('F'));
      }
      if (stuck || apart(start, path[path.length - 1]) < far) continue;
      const free = Array.from({ length: size * size }, (_, c) => c).filter((c) => !path.includes(c));
      return {
        size, start, facing, battery: path[path.length - 1], walls: r.shuffle(free).slice(0, Math.floor((size * size) / 5)),
        most: solution.length + (n >= 4 ? 1 : 4), palette: ['F', 'L', 'R', ...(loops ? (['2', '3', '4', '5'] as Block[]).filter((b) => Number(b) <= longest) : [])], solution,
      };
    }
  },
  begin: () => [],
  check: (p, s) => s.length <= p.most && drive(p, s).end === 'reached',
  solve: (p) => p.solution,
  prompt: () => 'Program the robot to reach the battery',
  answer: (p) => text(p.solution),
  given: (_, s) => text(s) || '–',
  tries: 3,
  help: (p) => (p.palette.length > 3 ? 'Tap blocks to add them. 3× does the next block three times.' : 'Tap blocks to add them'),
  hint: (p, s) => (drive(p, s).end === 'crashed' ? 'Crash! Change your program and try again.' : 'Not at the battery yet. Change your program and try again.'),
  View,
});
