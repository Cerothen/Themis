import type { ComponentChildren } from 'preact';

/** One thing in a picture. The two pictures have the same list, but for the differences. */
export interface Look { thing: string; x: number; y: number; k: number; color: string; n: number; text: string; flip: boolean; turn: number }

/** Colours that are easy to tell apart, also for colour-blind children: each only changes to its partners. */
export const PAINT: Record<string, { hex: string; to: string[] }> = {
  red: { hex: '#e5484d', to: ['yellow', 'white', 'blue'] }, orange: { hex: '#ff9533', to: ['blue', 'white', 'purple'] },
  yellow: { hex: '#ffd93d', to: ['red', 'blue', 'purple'] }, green: { hex: '#3fae5a', to: ['purple', 'yellow', 'white'] },
  blue: { hex: '#3e7bfa', to: ['yellow', 'orange', 'white'] }, purple: { hex: '#9b5de5', to: ['yellow', 'orange', 'white'] },
  white: { hex: '#ffffff', to: ['red', 'blue', 'purple'] },
};

/** What a thing looks like, around 0, 0 and within 28 units of it. `c` is its colour, `n` how many of its part. */
interface Thing {
  name: string;
  draw: (c: string, n: number, text: string) => ComponentChildren;
  /** What there can be more or fewer of: one, several, least, most. */
  part?: [one: string, many: string, min: number, max: number];
  /** Has a colour that can change: all of it, or the part named here. */
  paint?: true | string;
  /** Looks another way when mirrored. */
  sided?: true;
  /** Looks the same when tilted, or nearly. */
  round?: true;
  /** Shows a text: a number, a letter or a time. */
  shows?: 'number' | 'letter' | 'time';
}

const D = '#1b2333', W = '#ffffff';
const times = (n: number, f: (i: number) => ComponentChildren) => Array.from({ length: n }, (_, i) => f(i));
/** So many around a middle: called with the angle in degrees. */
const around = (n: number, f: (deg: number, i: number) => ComponentChildren) => times(n, (i) => f((360 / n) * i, i));
/** The middles of n things in a row of a width. */
const spread = (n: number, width: number, i: number) => (i - (n - 1) / 2) * (width / n);
const polar = (deg: number, r: number) => `${Math.cos((deg * Math.PI) / 180) * r} ${Math.sin((deg * Math.PI) / 180) * r}`;
/** Places for up to six dots on something round. */
const DOTS = [[0, 0], [-10, -8], [10, 8], [10, -9], [-10, 9], [0, -15]];
const star = (n: number, r: number) => times(n * 2, (i) => polar((180 / n) * i - 90, i % 2 ? r * 0.48 : r)).join(' ');

export const THINGS: Record<string, Thing> = {
  house: { name: 'house', paint: true, sided: true, part: ['window', 'windows', 1, 4], draw: (c, n) => <><rect x={14} y={-25} width={7} height={14} fill="#8d5a3b" /><rect x={-23} y={-6} width={46} height={32} fill={c} /><path d="M-28 -5 L0 -27 L28 -5 Z" fill="#b4513c" /><rect x={8} y={8} width={10} height={18} fill="#6b4a3a" />{times(n, (i) => <rect key={i} x={-19 + (i % 2) * 12} y={-1 + Math.floor(i / 2) * 13} width={9} height={9} fill="#bfe6ff" />)}</> },
  tree: { name: 'tree', paint: 'apples', part: ['apple', 'apples', 1, 6], draw: (c, n) => <><path d="M-4 27 L-3 4 L3 4 L5 27 Z" fill="#8d5a3b" /><path d="M-18 8 C-32 -2 -22 -20 -12 -18 C-8 -31 12 -31 13 -18 C26 -18 29 2 17 8 Z" fill="#4aa564" />{times(n, (i) => <circle key={i} cx={DOTS[i][0] * 1.15} cy={DOTS[i][1] * 0.85 - 6} r={4} fill={c} />)}</> },
  flower: { name: 'flower', paint: true, sided: true, part: ['petal', 'petals', 4, 8], draw: (c, n) => <><path d="M0 0 Q3 14 0 27" fill="none" stroke="#2f8f4a" stroke-width={3.5} /><path d="M1 18 Q12 6 17 12 Q12 21 1 20 Z" fill="#4fc36d" />{around(n, (d) => <ellipse key={d} transform={`translate(0 -9) rotate(${d - 90})`} cx={11} cy={0} rx={8} ry={n > 6 ? 4.6 : 6} fill={c} />)}<circle cy={-9} r={6} fill="#c77d1a" /></> },
  cloud: { name: 'cloud', part: ['raindrop', 'raindrops', 2, 5], draw: (_, n) => <><path d="M-18 5 C-30 4 -28 -11 -17 -10 C-14 -23 4 -24 8 -13 C22 -18 32 3 18 5 Z" fill={W} />{times(n, (i) => <path key={i} d={`M${spread(n, 38, i)} 10 q-4 8 0 10 q4 -2 0 -10 Z`} fill="#3e7bfa" stroke-width={0.8} />)}</> },
  sun: { name: 'sun', part: ['ray', 'rays', 6, 10], draw: (_, n) => <>{around(n, (d) => <path key={d} transform={`rotate(${d - 90})`} d="M15 -4 L27 0 L15 4 Z" fill="#ffb02e" />)}<circle r={14} fill="#ffd93d" /><circle cx={-5} cy={-3} r={1.6} fill={D} stroke="none" /><circle cx={5} cy={-3} r={1.6} fill={D} stroke="none" /><path d="M-5 4 Q0 9 5 4" fill="none" /></> },
  bird: { name: 'bird', paint: true, sided: true, draw: (c) => <><path d="M-26 -8 L-10 -2 L-14 8 Z" fill={c} /><ellipse cx={0} cy={2} rx={17} ry={12} fill={c} /><circle cx={14} cy={-8} r={9} fill={c} /><path d="M22 -10 L29 -6 L22 -4 Z" fill="#ffb02e" /><path d="M-9 0 Q2 -10 6 2 Q0 12 -9 0 Z" fill="rgba(0,0,0,.22)" /><circle cx={16} cy={-10} r={1.8} fill={D} stroke="none" /><path d="M-2 14 V22 M5 13 V22" fill="none" /></> },
  kite: { name: 'kite', paint: true, sided: true, part: ['bow', 'bows', 1, 4], draw: (c, n) => <><path d="M2 10 Q18 12 12 20 Q6 26 24 27" fill="none" /><path d="M-2 -28 L15 -10 L2 10 L-18 -10 Z" fill={c} /><path d="M-2 -28 L2 10 M-18 -10 H15" fill="none" />{times(n, (i) => { const [x, y] = [[7, 11], [13, 17], [10, 24], [20, 27]][i]; return <path key={i} d={`M${x} ${y} l-5 -3 v6 Z l5 -3 v6 Z`} fill="#ff8fc7" stroke-width={0.8} />; })}</> },
  balloon: { name: 'hot-air balloon', paint: true, part: ['stripe', 'stripes', 1, 4], draw: (c, n) => <><path d="M-8 8 L-5 18 M8 8 L5 18" fill="none" /><rect x={-7} y={18} width={14} height={9} rx={2} fill="#a8703f" /><path d="M0 -28 C22 -28 24 -6 9 9 H-9 C-24 -6 -22 -28 0 -28 Z" fill={c} />{times(n, (i) => <path key={i} d={`M${spread(n, 30, i)} ${-26 + Math.abs(spread(n, 30, i)) * 0.5} V${7 - Math.abs(spread(n, 30, i)) * 0.6}`} stroke={D} stroke-width={3} />)}</> },
  butterfly: { name: 'butterfly', paint: true, part: ['spot', 'spots', 1, 4], draw: (c, n) => <><path d="M0 0 C-8 -30 -34 -20 -22 0 C-30 20 -8 24 0 4 C8 24 30 20 22 0 C34 -20 8 -30 0 0 Z" fill={c} /><ellipse cx={0} cy={0} rx={3} ry={14} fill={D} /><path d="M-1 -13 L-7 -23 M1 -13 L7 -23" fill="none" />{times(n, (i) => <circle key={i} cx={[-15, 15, -13, 13][i]} cy={[-10, -10, 9, 9][i]} r={4} fill={D} stroke="none" />)}</> },
  car: { name: 'car', paint: true, sided: true, part: ['window', 'windows', 1, 3], draw: (c, n) => <><path d="M-27 12 V0 L-18 -2 L-12 -15 H9 L16 -2 L27 2 V12 Z" fill={c} />{times(n, (i) => <rect key={i} x={-10 + (i * 20) / n} y={-12} width={20 / n - 2} height={9} fill="#bfe6ff" />)}<circle cx={-15} cy={13} r={7} fill={D} /><circle cx={15} cy={13} r={7} fill={D} /><circle cx={-15} cy={13} r={2.5} fill={W} /><circle cx={15} cy={13} r={2.5} fill={W} /><rect x={22} y={2} width={5} height={4} fill="#ffd93d" /></> },
  bus: { name: 'bus', paint: true, sided: true, part: ['window', 'windows', 2, 5], draw: (c, n) => <><path d="M-28 14 V-15 H22 L28 -2 V14 Z" fill={c} />{times(n, (i) => <rect key={i} x={-24 + (i * 40) / n} y={-10} width={40 / n - 2.5} height={9} fill="#bfe6ff" />)}<path d="M-28 5 H28" fill="none" /><circle cx={-15} cy={15} r={7} fill={D} /><circle cx={15} cy={15} r={7} fill={D} /><circle cx={-15} cy={15} r={2.5} fill={W} /><circle cx={15} cy={15} r={2.5} fill={W} /></> },
  boat: { name: 'boat', paint: 'sail', sided: true, part: ['stripe', 'stripes', 1, 3], draw: (c, n) => <><path d="M0 8 V-27" fill="none" stroke-width={3} /><path d="M2 -26 L25 5 H2 Z" fill={c} />{times(n, (i) => { const y = -1 - i * 7; return <path key={i} d={`M2 ${y} H${21 - (1 - y) * 0.72}`} stroke={D} stroke-width={2.5} />; })}<path d="M-3 -19 L-16 5 H-3 Z" fill={W} /><path d="M-26 9 H27 L18 24 H-18 Z" fill="#8d5a3b" /></> },
  fish: { name: 'fish', paint: true, sided: true, part: ['stripe', 'stripes', 1, 4], draw: (c, n) => <><path d="M-13 0 L-28 -13 V13 Z" fill={c} /><ellipse cx={3} rx={23} ry={15} fill={c} />{times(n, (i) => <path key={i} d={`M${-11 + i * 7} -9 Q${-6 + i * 7} 0 ${-11 + i * 7} 9`} fill="none" stroke={D} stroke-width={2.6} />)}<circle cx={18} cy={-4} r={3.4} fill={W} /><circle cx={19} cy={-4} r={1.5} fill={D} stroke="none" /></> },
  starfish: { name: 'starfish', paint: true, part: ['arm', 'arms', 5, 8], draw: (c, n) => <><polygon points={star(n, 27)} fill={c} stroke-width={3} stroke-linejoin="round" /><circle cx={-4} cy={-3} r={1.7} fill={D} stroke="none" /><circle cx={4} cy={-3} r={1.7} fill={D} stroke="none" /><path d="M-4 3 Q0 7 4 3" fill="none" /></> },
  umbrella: { name: 'umbrella', paint: true, sided: true, draw: (c) => <g transform="rotate(14)"><path d="M0 -20 V27" fill="none" stroke-width={3.5} /><path d="M-26 -2 Q-22 -26 0 -26 Q22 -26 26 -2 Q17 -8 9 -2 Q0 -8 -9 -2 Q-17 -8 -26 -2 Z" fill={c} /><path d="M-9 -2 Q-8 -20 0 -26 Q8 -20 9 -2" fill="rgba(255,255,255,.45)" /></g> },
  ball: { name: 'ball', round: true, paint: true, part: ['dot', 'dots', 1, 6], draw: (c, n) => <><circle r={23} fill={c} />{times(n, (i) => <circle key={i} cx={DOTS[i][0]} cy={DOTS[i][1]} r={4.2} fill={D} stroke="none" />)}</> },
  octopus: { name: 'octopus', paint: true, part: ['arm', 'arms', 5, 8], draw: (c, n) => <>{times(n, (i) => { const x = spread(n, 48, i); return <path key={i} d={`M${x * 0.55} 4 Q${x * 1.1} 12 ${x} 25`} fill="none" stroke={D} stroke-width={6} stroke-linecap="round" />; })}{times(n, (i) => { const x = spread(n, 48, i); return <path key={i} d={`M${x * 0.55} 4 Q${x * 1.1} 12 ${x} 25`} fill="none" stroke={c} stroke-width={3.6} stroke-linecap="round" />; })}<path d="M-18 7 C-26 -34 26 -34 18 7 Q0 13 -18 7 Z" fill={c} /><circle cx={-6} cy={-7} r={4.4} fill={W} /><circle cx={6} cy={-7} r={4.4} fill={W} /><circle cx={-5} cy={-6} r={1.9} fill={D} stroke="none" /><circle cx={7} cy={-6} r={1.9} fill={D} stroke="none" /></> },
  jellyfish: { name: 'jellyfish', paint: true, part: ['tentacle', 'tentacles', 3, 6], draw: (c, n) => <>{times(n, (i) => { const x = spread(n, 40, i); return <path key={i} d={`M${x} 0 q6 7 0 13 q-6 6 0 13`} fill="none" stroke-width={2.4} />; })}<path d="M-23 2 C-23 -34 23 -34 23 2 Q12 -4 0 2 Q-12 -4 -23 2 Z" fill={c} /></> },
  snail: { name: 'snail', paint: 'shell', sided: true, draw: (c) => <><path d="M-27 20 Q-10 10 12 14 L17 -8 Q26 -12 26 0 Q26 22 10 22 H-22 Z" fill="#e8c28c" /><path d="M19 -9 L16 -20 M23 -9 L26 -19" fill="none" /><circle cx={-4} cy={0} r={18} fill={c} /><path d="M-4 0 q5 -6 8 1 q0 10 -11 8 q-9 -6 -4 -16 q10 -9 19 1" fill="none" stroke-width={2.4} /></> },
  mushroom: { name: 'mushroom', paint: true, part: ['dot', 'dots', 1, 5], draw: (c, n) => <><path d="M-8 0 L-10 24 Q0 28 10 24 L8 0 Z" fill="#f6e7cf" /><path d="M-26 3 C-24 -32 24 -32 26 3 Q0 9 -26 3 Z" fill={c} />{times(n, (i) => <circle key={i} cx={[0, -13, 13, -7, 8][i]} cy={[-14, -7, -7, -1, -1][i]} r={3.7} fill={D} stroke="none" />)}</> },
  ladybug: { name: 'ladybug', paint: true, part: ['dot', 'dots', 2, 6], draw: (c, n) => <><circle cy={-15} r={9} fill={D} /><path d="M-4 -22 L-9 -28 M4 -22 L9 -28" fill="none" /><ellipse cy={5} rx={21} ry={20} fill={c} /><path d="M0 -15 V25" fill="none" />{times(n, (i) => <circle key={i} cx={i % 2 ? 10 : -10} cy={-5 + Math.floor(i / 2) * 10} r={3.8} fill={D} stroke="none" />)}</> },
  rocket: { name: 'rocket', paint: true, part: ['round window', 'round windows', 1, 3], draw: (c, n) => <><path d="M-6 17 Q0 34 6 17 Z" fill="#ff9533" /><path d="M-10 4 L-21 19 L-9 16 Z M10 4 L21 19 L9 16 Z" fill="#8a94a6" /><path d="M0 -28 C15 -14 13 6 9 17 H-9 C-13 6 -15 -14 0 -28 Z" fill={c} />{times(n, (i) => <circle key={i} cy={-11 + i * 9.5} r={3.9} fill="#bfe6ff" />)}</> },
  planet: { name: 'planet', paint: true, sided: true, part: ['moon', 'moons', 1, 4], draw: (c, n) => <><circle r={16} fill={c} /><ellipse rx={27} ry={7} transform="rotate(-18)" fill="none" stroke={D} stroke-width={5.5} /><ellipse rx={27} ry={7} transform="rotate(-18)" fill="none" stroke="#ffe9a8" stroke-width={3} /><path d="M-16 0 A16 16 0 0 1 16 0 Z" transform="rotate(-18)" fill={c} stroke="none" />{times(n, (i) => <circle key={i} cx={[-17, 18, -21, 3][i]} cy={[-19, 18, 18, 24][i]} r={3.4} fill={W} />)}</> },
  alien: { name: 'alien', paint: true, part: ['eye', 'eyes', 1, 4], draw: (c, n) => <><path d="M-8 -18 L-14 -28 M8 -18 L14 -28" fill="none" /><path d="M-20 26 C-32 -28 32 -28 20 26 L10 20 L0 26 L-10 20 Z" fill={c} />{times(n, (i) => <g key={i}><circle cx={spread(n, 32, i)} cy={-5} r={Math.min(6, 15 / n)} fill={W} /><circle cx={spread(n, 32, i)} cy={-4} r={2} fill={D} stroke="none" /></g>)}<path d="M-8 8 Q0 14 8 8" fill="none" /></> },
  ufo: { name: 'flying saucer', paint: true, part: ['light', 'lights', 3, 6], draw: (c, n) => <><path d="M-13 -3 C-13 -27 13 -27 13 -3 Z" fill="#bfe6ff" /><ellipse cy={4} rx={28} ry={11} fill={c} />{times(n, (i) => <circle key={i} cx={spread(n, 46, i)} cy={5} r={2.8} fill={D} />)}</> },
  moon: { name: 'moon', sided: true, draw: () => <path d="M10 -25 A26 26 0 1 0 10 25 A27 27 0 0 1 10 -25 Z" fill="#ffe9a8" /> },
  star: { name: 'star', round: true, paint: true, part: ['point', 'points', 4, 7], draw: (c, n) => <polygon points={star(n, 25)} fill={c} stroke-linejoin="round" /> },
  lamp: { name: 'lamp', paint: true, sided: true, draw: (c) => <><path d="M-14 25 H8 M-3 25 L-10 2 L8 -13" fill="none" stroke-width={3.5} /><path d="M2 -24 L24 -8 L10 4 L-3 -14 Z" fill={c} /><circle cx={16} cy={-1} r={4.5} fill="#ffe27a" /></> },
  clock: { name: 'clock', shows: 'time', draw: (_, __, text) => { const [h, m] = text.split(':').map(Number); return <><circle r={26} fill="#8d5a3b" /><circle r={21} fill={W} />{around(12, (d) => <path key={d} transform={`rotate(${d})`} d={d % 90 ? 'M17 0 H19' : 'M15 0 H19'} fill="none" />)}<path transform={`rotate(${h * 30 + m / 2})`} d="M0 2 V-10" stroke={D} stroke-width={4} stroke-linecap="round" /><path transform={`rotate(${m * 6})`} d="M0 2 V-16" stroke="#e5484d" stroke-width={2.4} stroke-linecap="round" /></>; } },
  sign: { name: 'sign', shows: 'number', draw: (_, __, text) => <><path d="M0 6 V27" fill="none" stroke-width={4} /><rect x={-27} y={-20} width={54} height={28} rx={4} fill="#fff4d6" /><text y={-5} text-anchor="middle" dominant-baseline="central" font-size={text.length > 4 ? 16 : text.length > 3 ? 19 : 23} font-weight={800} fill={D} stroke="none">{text}</text></> },
  block: { name: 'toy block', paint: true, shows: 'letter', draw: (c, _, text) => <><rect x={-22} y={-22} width={44} height={44} rx={5} fill={c} /><rect x={-16} y={-16} width={32} height={32} rx={3} fill={W} /><text y={1} text-anchor="middle" dominant-baseline="central" font-size={27} font-weight={800} fill={D} stroke="none">{text}</text></> },
  pizza: { name: 'pizza', part: ['slice', 'slices', 2, 7], draw: (_, n) => <><circle r={27} fill="#e9eef5" />{times(n, (i) => <g key={i} transform={`rotate(${i * 45 - 90})`}><path d={`M0 0 L${polar(0, 24)} A24 24 0 0 1 ${polar(45, 24)} Z`} fill="#ffcf5c" /><circle cx={14} cy={6} r={3.2} fill="#e5484d" stroke="none" /></g>)}</> },
  cat: { name: 'cat', paint: true, sided: true, part: ['stripe', 'stripes', 1, 4], draw: (c, n) => <><path d="M-19 17 C-34 14 -26 -6 -23 -12" fill="none" stroke={D} stroke-width={7} stroke-linecap="round" /><path d="M-19 17 C-34 14 -26 -6 -23 -12" fill="none" stroke={c} stroke-width={4.4} stroke-linecap="round" /><path d="M-21 25 C-24 0 0 -4 14 4 V25 Z" fill={c} />{times(n, (i) => <path key={i} d={`M${-14 + i * 7} ${3 + Math.abs(1.5 - i) * 1.5} v9`} stroke={D} stroke-width={2.6} />)}<path d="M1 -8 L2 -25 L10 -18 H16 L24 -25 L25 -8 Q24 5 13 5 Q2 5 1 -8 Z" fill={c} /><circle cx={9} cy={-9} r={1.8} fill={D} stroke="none" /><circle cx={18} cy={-9} r={1.8} fill={D} stroke="none" /><path d="M10 -3 Q13 0 16 -3" fill="none" /></> },
  books: { name: 'pile of books', part: ['book', 'books', 2, 5], draw: (_, n) => <>{times(n, (i) => <rect key={i} x={[-24, -20, -23, -17, -21][i]} y={16 - i * 10} width={[48, 42, 44, 36, 40][i]} height={9} rx={2} fill={['#3e7bfa', '#e5484d', '#ffd93d', '#3fae5a', '#9b5de5'][i]} />)}</> },
  plant: { name: 'plant', paint: 'pot', part: ['leaf', 'leaves', 2, 6], draw: (c, n) => <>{times(n, (i) => <path key={i} transform={`translate(0 6) rotate(${spread(n, 170, i)})`} d="M0 0 Q-8 -16 0 -31 Q8 -16 0 0 Z" fill="#4aa564" />)}<path d="M-15 5 H15 L11 27 H-11 Z" fill={c} /></> },
  gift: { name: 'present', paint: true, draw: (c) => <><rect x={-22} y={-9} width={44} height={34} fill={c} /><path d="M0 -9 V25 M-22 6 H22" stroke="#ff8fc7" stroke-width={6} /><path d="M0 -9 C-22 -30 -20 -6 0 -9 C22 -30 20 -6 0 -9 Z" fill="#ff8fc7" /></> },
  seaweed: { name: 'seaweed', part: ['strand', 'strands', 2, 5], draw: (_, n) => <>{times(n, (i) => <path key={i} d={`M${spread(n, 46, i)} 27 q-8 -12 0 -24 q8 -12 0 ${-26 + Math.abs(spread(n, 46, i)) * 0.6}`} fill="none" stroke="#1f8a5b" stroke-width={5} stroke-linecap="round" />)}</> },
  shell: { name: 'shell', paint: true, part: ['groove', 'grooves', 2, 5], draw: (c, n) => <><path d="M-6 22 C-34 6 -26 -24 0 -24 C26 -24 34 6 6 22 Z" fill={c} />{times(n, (i) => <path key={i} d={`M${spread(n, 6, i)} 20 L${spread(n, 40, i)} ${-19 + Math.abs(spread(n, 40, i)) * 0.5}`} fill="none" stroke-width={2.2} />)}</> },
};

export function Drawing({ look }: { look: Look }) {
  const { x, y, k, flip, turn, color, n, text, thing } = look;
  return <g transform={`translate(${x} ${y}) rotate(${turn}) scale(${flip ? -k : k} ${k})`} stroke={D} stroke-width={1.6} stroke-linejoin="round">{THINGS[thing].draw(PAINT[color].hex, n, text)}</g>;
}

type Area = [x0: number, y0: number, x1: number, y1: number];
interface Scene { back: ComponentChildren; zones: { area: Area; things: string[] }[] }
const hill = (color: string, d: string) => <path d={d} fill={color} />;

/** Pictures of 400 by 300, and what can be where in them. */
export const SCENES: Record<string, Scene> = {
  garden: {
    back: <><rect width={400} height={300} fill="#a9dcf5" />{hill('#8fd08a', 'M0 150 Q90 90 200 140 T400 120 V300 H0 Z')}{hill('#74bf6c', 'M0 190 Q120 150 240 185 T400 175 V300 H0 Z')}</>,
    zones: [{ area: [0, 0, 400, 105], things: ['sun', 'cloud', 'bird', 'kite', 'balloon', 'butterfly'] }, { area: [0, 120, 400, 300], things: ['house', 'tree', 'flower', 'mushroom', 'ladybug', 'snail', 'cat', 'ball', 'sign', 'flower', 'butterfly'] }],
  },
  beach: {
    back: <><rect width={400} height={300} fill="#bfe9ff" /><rect y={95} width={400} height={110} fill="#4db4dd" /><path d="M0 125 q20 -8 40 0 t40 0 t40 0 t40 0 t40 0 t40 0 t40 0 t40 0 t40 0 t40 0" fill="none" stroke="#8fd6ef" stroke-width={3} />{hill('#f6dc9a', 'M0 195 Q100 175 210 198 T400 185 V300 H0 Z')}</>,
    zones: [{ area: [0, 0, 400, 90], things: ['sun', 'cloud', 'bird', 'kite', 'balloon'] }, { area: [0, 90, 400, 185], things: ['boat', 'fish', 'boat', 'jellyfish'] }, { area: [0, 195, 400, 300], things: ['umbrella', 'ball', 'starfish', 'shell', 'octopus', 'sign', 'snail'] }],
  },
  sea: {
    back: <><rect width={400} height={300} fill="#1f7fb5" /><path d="M60 0 L120 0 L60 300 L-60 300 Z M210 0 L250 0 L240 300 L150 300 Z M330 0 L380 0 L420 300 L320 300 Z" fill="rgba(255,255,255,.08)" />{hill('#d9c184', 'M0 245 Q80 225 180 246 T400 235 V300 H0 Z')}</>,
    zones: [{ area: [0, 0, 400, 215], things: ['fish', 'jellyfish', 'octopus', 'fish', 'fish'] }, { area: [0, 205, 400, 300], things: ['starfish', 'shell', 'seaweed', 'snail', 'sign', 'seaweed'] }],
  },
  space: {
    back: <><rect width={400} height={300} fill="#2b2f63" />{times(40, (i) => <circle key={i} cx={(i * i * 37 + i * 59) % 397} cy={(i * i * 23 + i * 101) % 229} r={1 + (i % 3) * 0.5} fill="#cdd6ff" />)}{hill('#a9adc9', 'M0 240 Q110 205 220 238 T400 228 V300 H0 Z')}</>,
    zones: [{ area: [0, 0, 400, 205], things: ['rocket', 'planet', 'ufo', 'star', 'moon', 'planet', 'star'] }, { area: [0, 200, 400, 300], things: ['alien', 'sign', 'car', 'alien', 'rocket'] }],
  },
  street: {
    back: <><rect width={400} height={300} fill="#c9e9fb" /><path d="M0 130 V70 H40 V45 H85 V95 H125 V60 H170 V100 H215 V50 H255 V85 H300 V35 H345 V75 H400 V130 Z" fill="#a4c3d8" /><rect y={125} width={400} height={70} fill="#8fcb87" /><rect y={195} width={400} height={105} fill="#7b8494" /><path d="M10 248 H400" stroke="#ffffff" stroke-width={4} stroke-dasharray="26 20" /></>,
    zones: [{ area: [0, 0, 400, 80], things: ['sun', 'cloud', 'bird', 'balloon', 'cloud'] }, { area: [0, 95, 400, 200], things: ['house', 'tree', 'clock', 'sign', 'house', 'flower', 'cat'] }, { area: [0, 200, 400, 300], things: ['car', 'bus', 'car', 'bus'] }],
  },
  room: {
    back: <><rect width={400} height={300} fill="#f3d9b8" />{times(10, (i) => <rect key={i} x={i * 40} width={20} height={175} fill="#efd0a8" />)}<rect y={172} width={400} height={6} fill="#fff" /><rect y={178} width={400} height={122} fill="#c98f5c" /><ellipse cx={200} cy={248} rx={175} ry={42} fill="#88b7c9" /></>,
    zones: [{ area: [0, 0, 400, 165], things: ['clock', 'kite', 'moon', 'star', 'balloon', 'butterfly', 'clock'] }, { area: [0, 165, 400, 300], things: ['cat', 'books', 'plant', 'lamp', 'gift', 'block', 'ball', 'pizza', 'block', 'car', 'rocket'] }],
  },
};
