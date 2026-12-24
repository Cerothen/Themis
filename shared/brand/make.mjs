// Draws the product's own look into look.json, which the web app, the Windows and iPhone pages and
// the Android app all read: run `node shared/brand/make.mjs` after a change here. A build for another
// product changes this folder. See docs/spec/branding.md.
import { readFileSync, writeFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const r = (n) => +n.toFixed(2);

// --- Colours --------------------------------------------------------------------------------------
// Every colour of a scene or a device page is the main colour moved towards another one by a share.
// So a server's own main colour changes all of them together.
const colors = { main: '#0A6B63', accent: '#FF8A5C', paper: '#F6F1E1', black: '#000000', white: '#FFFFFF' };
const mix = {
  dark: {
    sky: ['black', 0.41], ring: ['black', 0.32], far: ['black', 0.22], mid: ['black', 0.06], near: ['black', 0.56], tree: ['white', 0.1], cloud: ['black', 0.18], trim: ['black', 0.04],
    t0: ['black', 0.41], t1: ['black', 0.27], t2: ['black', 0.17], t3: ['black', 0], temple: ['paper', 1], hi: ['paper', 1],
  },
  light: {
    sky: ['paper', 1], ring: ['paper', 0.96], far: ['paper', 0.86], mid: ['paper', 0.67], near: ['paper', 0], tree: ['white', 0.16], cloud: ['white', 1], trim: ['white', 0.16],
    t0: ['paper', 1], t1: ['paper', 0.95], t2: ['paper', 0.89], t3: ['paper', 0.8], temple: ['paper', 0], hi: ['paper', 0],
  },
  // The pages of the device apps, which are always dark.
  page: {
    back: ['black', 0.74], card: ['black', 0.62], raised: ['black', 0.36], line: ['black', 0.12], field: ['black', 0.82], fill: ['white', 0.05], bright: ['white', 0.48], soft: ['paper', 0.72], text: ['paper', 1],
  },
};

// --- The mark (512 x 512) -------------------------------------------------------------------------
const circle = (x, y, q) => `M${r(x - q)} ${r(y)}A${r(q)} ${r(q)} 0 1 1 ${r(x + q)} ${r(y)}A${r(q)} ${r(q)} 0 1 1 ${r(x - q)} ${r(y)}Z`;
const wave = (cx, cy, R, w, deg = 46) => {
  const a = (deg * Math.PI) / 180, o = R + w / 2, i = R - w / 2, p = (q, g) => `${r(cx + g * q * Math.sin(a))} ${r(cy - q * Math.cos(a))}`;
  return `M${p(o, -1)}A${o} ${o} 0 0 1 ${p(o, 1)}A${w / 2} ${w / 2} 0 0 1 ${p(i, 1)}A${i} ${i} 0 0 0 ${p(i, -1)}A${w / 2} ${w / 2} 0 0 1 ${p(o, -1)}Z`;
};
const waves = [circle(256, 165, 12), wave(256, 165, 32, 14), wave(256, 165, 59, 14)];
const mark = {
  // The waves are holes in the roof (even-odd).
  roof: 'M243 51.5Q256 44 269 51.5L444 160Q456 168 456 181V185Q456 198 443 198H69Q56 198 56 185V181Q56 168 68 160Z' + waves.join(''),
  left: circle(136, 250, 34) + 'M98 412V334Q98 296 136 296T174 334V412Z',
  right: circle(376, 250, 34) + 'M338 412V334Q338 296 376 296T414 334V412Z',
  base: 'M66 428H446Q456 428 456 438V454Q456 464 446 464H66Q56 464 56 454V438Q56 428 66 428Z',
  child: circle(256, 310, 30) + 'M222 412V384Q222 350 256 350T290 384V412Z',
  waves,
};

// --- Scenes ---------------------------------------------------------------------------------------
// A scene is a list of paths with the role of their colour: f fills, s draws a line w wide. Parts
// with `own` belong to the product's logo and are left out where a server has another one.

/** Moves, turns (quarter turns about 50,50) and scales a path of M L H V A Q T C Z in absolute numbers. */
function move(d, x, y, turn = 0, k = 1) {
  const to = (a, b) => { for (let i = 0; i < turn; i++) [a, b] = [100 - b, a]; return `${r(x + a * k)} ${r(y + b * k)}`; };
  let cx = 0, cy = 0, sx = 0, sy = 0, out = '';
  for (const [, c, rest] of d.matchAll(/([MLHVAQTCZ])([^MLHVAQTCZ]*)/g)) {
    const n = (rest.match(/-?[\d.]+/g) ?? []).map(Number), take = { M: 2, L: 2, H: 1, V: 1, A: 7, Q: 4, T: 2, C: 6, Z: 0 }[c];
    if (c === 'Z') { out += 'Z'; [cx, cy] = [sx, sy]; continue; }
    for (let i = 0; i < n.length; i += take) {
      const v = n.slice(i, i + take);
      if (c === 'H') { cx = v[0]; out += `L${to(cx, cy)}`; continue; }
      if (c === 'V') { cy = v[0]; out += `L${to(cx, cy)}`; continue; }
      if (c === 'A') out += `A${r(v[0] * k)} ${r(v[1] * k)} 0 ${v[3]} ${v[4]} ${to(v[5], v[6])}`;
      else out += c + Array.from({ length: take / 2 }, (_, j) => to(v[2 * j], v[2 * j + 1])).join(' ');
      [cx, cy] = v.slice(-2);
      if (c === 'M') [sx, sy] = [cx, cy];
    }
  }
  return out;
}
const box = (x, y, w, h, q = 0) => (q
  ? `M${r(x + q)} ${r(y)}H${r(x + w - q)}A${r(q)} ${r(q)} 0 0 1 ${r(x + w)} ${r(y + q)}V${r(y + h - q)}A${r(q)} ${r(q)} 0 0 1 ${r(x + w - q)} ${r(y + h)}H${r(x + q)}A${r(q)} ${r(q)} 0 0 1 ${r(x)} ${r(y + h - q)}V${r(y + q)}A${r(q)} ${r(q)} 0 0 1 ${r(x + q)} ${r(y)}Z`
  : `M${r(x)} ${r(y)}H${r(x + w)}V${r(y + h)}H${r(x)}Z`);
const tree = (x, y, h) => box(x - h * 0.045, y - h * 0.2, h * 0.09, h * 0.2) + box(x - h * 0.15, y - h, h * 0.3, h * 0.86, h * 0.15);
const cloud = (x, y, u) => box(x, y, u * 4, u, u / 2) + box(x + u, y - u * 0.75, u * 2.2, u * 1.4, u * 0.7);
/** Stepped ground from [x, height] in blocks of u. */
const ground = (W, H, u, steps) => `M0 ${H}` + steps.map(([x, h], i) => (i ? `H${r(x * u)}` : '') + `V${r(H - h * u)}`).join('') + `H${W}V${H}Z`;
/** The mark standing on (x, y). */
const temple = (x, y, k) => {
  const at = (d) => move(d, x - 256 * k, y - 464 * k, 0, k);
  return [{ own: true, f: 'temple', d: at(mark.roof + mark.left + mark.right + mark.base) }, { own: true, f: 'accent', d: at(mark.child) }];
};
const greekKey = (W, H, k) => Array.from({ length: Math.ceil(W / k) }, (_, i) => `M${r(i * k)} ${H - 8}H${r(i * k + k * 0.84)}V${r(H - 8 - k * 0.62)}H${r(i * k + k * 0.32)}V${r(H - 8 - k * 0.28)}H${r(i * k + k * 0.56)}`).join('');
const rings = (x, y, all, w) => ({ s: 'ring', w, d: all.map((q) => circle(x, y, q).replace('Z', '')).join('') });

function hillWide() {
  const W = 1920, H = 1080, u = 60, y = H - 7 * u, k = 0.78;
  const house = (x, h, w) => `M${x * u} ${H - h * u}V${r(H - (h + 1.2) * u)}L${(x + w / 2) * u} ${H - (h + 2) * u}L${(x + w) * u} ${r(H - (h + 1.2) * u)}V${H - h * u}Z`;
  return { w: W, h: H, items: [
    { f: 'sky', d: box(0, 0, W, H) }, rings(390, y - 299 * k, [1230, 960, 690, 420], 90), { f: 'accent', d: circle(1560, 300, 92) },
    { f: 'cloud', d: cloud(1330, 240, 46) + cloud(1010, 150, 34) + cloud(1640, 470, 40) },
    { f: 'far', d: ground(W, H, u, [[0, 5], [2, 7], [4, 6.4], [10, 5.6], [13, 4], [17, 5], [20, 7], [23, 9], [29, 7]]) + house(24.2, 9, 2) + house(26.6, 9, 1.6) },
    { f: 'mid', d: tree(1275, H - 5 * u, 190) + tree(1225, H - 5 * u, 130) },
    { f: 'mid', d: ground(W, H, u, [[0, 4], [1.5, 5], [2.5, 7], [10.5, 5], [12.5, 3], [18, 3.6], [21, 5], [25, 6], [30, 4.4]]) },
    ...temple(390, y, k),
    { f: 'tree', d: tree(700, H - 5 * u, 210) + tree(105, H - 4.9 * u, 230) + tree(1560, H - 5.9 * u, 250) + tree(1650, H - 5.9 * u, 180) + tree(1745, H - 5.9 * u, 220) },
    { f: 'near', d: ground(W, H, u, [[0, 3], [2, 2], [7, 1.5], [9, 1], [20, 1.6], [24, 2.4], [28, 3.2]]) },
    { s: 'trim', w: 5, d: greekKey(W, H, u * 0.62) },
  ] };
}
function hillTall() {
  const W = 1080, H = 1920, u = 60, y = H - 3.4 * u, k = 0.56;
  return { w: W, h: H, items: [
    { f: 'sky', d: box(0, 0, W, H) }, rings(540, y - 299 * k, [1250, 1000, 750, 500], 90), { f: 'accent', d: circle(850, 300, 84) },
    { f: 'cloud', d: cloud(640, 250, 44) + cloud(110, 420, 38) },
    { f: 'far', d: ground(W, H, u, [[0, 5], [2, 4], [5, 2.8], [12, 3.8], [14, 5], [16, 6]]) },
    { f: 'mid', d: tree(75, H - 4.9 * u, 170) + tree(1015, H - 5.9 * u, 150) },
    { f: 'mid', d: ground(W, H, u, [[0, 1.8], [2.5, 2.6], [5, 3.4], [13, 2.6], [15.5, 1.8]]) },
    ...temple(540, y, k),
    { f: 'tree', d: tree(235, H - 2.5 * u, 220) + tree(100, H - 1.7 * u, 170) + tree(860, H - 2.5 * u, 190) + tree(985, H - 1.7 * u, 230) },
    { f: 'near', d: ground(W, H, u, [[0, 1.6], [2, 1.2], [5, 0.8], [13, 1.2], [16, 1.6]]) },
    { s: 'trim', w: 5, d: greekKey(W, H, u * 0.62) },
  ] };
}
/** A quiet strip for the foot of a menu or page: no sky, no logo. */
function foot() {
  const W = 480, H = 150, u = 15;
  return { w: W, h: H, items: [
    { f: 'far', d: ground(W, H, u, [[0, 4], [4, 5.4], [11, 4], [16, 3], [21, 4.4], [26, 6], [30, 5]]) + `M405 60V44L420 32L435 44V60Z` },
    { f: 'far', d: tree(40, H - 4 * u, 52) + tree(250, H - 3 * u, 40) + tree(272, H - 3 * u, 58) },
    { f: 'mid', d: tree(120, H - 2.4 * u, 62) + tree(146, H - 2.4 * u, 44) + tree(352, H - 2.8 * u, 66) + ground(W, H, u, [[0, 1.6], [5, 2.4], [12, 1.4], [18, 2], [22, 2.8], [28, 2]]) },
  ] };
}

/** A pattern of square blocks of 100, coloured by role. Blocks of one colour make one path. */
function blocks(cols, rows, seed) {
  let s = seed;
  const q = () => { s = (s + 0x6d2b79f5) | 0; let t = Math.imul(s ^ (s >>> 15), 1 | s); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
  const tile = {
    quarter: 'M0 0H100A100 100 0 0 1 0 100Z', arch: 'M18 100V50A32 32 0 0 1 82 50V100Z', roof: 'M50 22L100 56V72H0V56ZM0 84H100V100H0Z',
    columns: box(8, 8, 20, 84) + box(40, 8, 20, 84) + box(72, 8, 20, 84) + box(0, 0, 100, 8) + box(0, 92, 100, 8),
    waves: 'M0 4.5A95.5 95.5 0 0 1 95.5 100H80.5A80.5 80.5 0 0 0 0 19.5ZM0 34.5A65.5 65.5 0 0 1 65.5 100H50.5A50.5 50.5 0 0 0 0 49.5ZM0 72A28 28 0 0 1 28 100H0Z',
    person: circle(50, 32, 17) + 'M24 100V80Q24 54 50 54T76 80V100Z',
    key: 'M0 88H88V24H36V56H56V46H68V68H24V12H100V100H0Z', steps: 'M0 100V75H25V50H50V25H75V0H100V100Z', circle: circle(50, 50, 36), plain: '',
  };
  const turns = new Set(['quarter', 'waves', 'steps', 'key']), names = ['quarter', 'quarter', 'arch', 'roof', 'columns', 'waves', 'key', 'steps', 'circle', 'plain', 'person', 'plain'];
  const under = {}, over = {}, grid = [], bright = [], add = (to, role, d) => { to[role] = (to[role] ?? '') + d; };
  for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) {
    let n;
    do n = names[Math.floor(q() * names.length)]; while (n === grid[y * cols + x - 1] || n === grid[(y - 1) * cols + x]);
    grid[y * cols + x] = n;
    const a = `t${Math.floor(q() * 3)}`;
    let b;
    do b = `t${Math.floor(q() * 4)}`; while (b === a);
    // A few blocks in full colour, never close together.
    if (['person', 'quarter', 'circle', 'waves', 'roof'].includes(n) && bright.every((p) => Math.hypot(p[0] - x, p[1] - y) >= 3.2) && q() < 0.5) {
      b = n === 'person' || n === 'circle' || q() < 0.35 ? 'accent' : 'hi';
      bright.push([x, y]);
    }
    if (a !== 't0') add(under, a, box(x * 100, y * 100, 100, 100));
    if (tile[n]) add(over, b, move(tile[n], x * 100, y * 100, turns.has(n) ? Math.floor(q() * 4) : 0));
  }
  const list = (o) => Object.entries(o).map(([f, d]) => ({ f, d }));
  return { w: cols * 100, h: rows * 100, items: [{ f: 't0', d: box(0, 0, cols * 100, rows * 100) }, ...list(under), ...list(over)] };
}

const { name, wordmark } = JSON.parse(readFileSync(new URL('name.json', here), 'utf8'));
const look = { name, colors, mix, mark, wordmark, scenes: { hillWide: hillWide(), hillTall: hillTall(), blocks: blocks(16, 14, 7), foot: foot() } };
writeFileSync(new URL('look.json', here), JSON.stringify(look) + '\n');
