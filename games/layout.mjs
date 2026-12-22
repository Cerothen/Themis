// Opens the built games in Chromium at the sizes children have and fails when one doesn't fit:
// `node layout.mjs [game,game]`. Leaves a picture per game in out/ (rows: grades, columns: sizes).
import { mkdirSync, readFileSync, readdirSync } from 'node:fs';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const here = fileURLToPath(new URL('.', import.meta.url));
let chromium;
try { ({ chromium } = createRequire(import.meta.url)('playwright')); } catch { ({ chromium } = createRequire(`${here}../web/`)('playwright')); }
const packages = `${here}../server/internal/games/builtin`;
const host = readFileSync(`${here}../shared/games/host.js`, 'utf8');
const only = process.argv[2]?.split(',');
const GRADES = ['JK', 'G1', 'G3', 'G5', 'G8'];
const SIZES = [[360, 560], [640, 300], [1100, 640], [760, 1040]];
const SEEDS = ['11', '12', '13'];

/** The page in a package: its second file. */
function page(key) {
  const tar = readFileSync(`${packages}/${key}.tar`);
  const size = (at) => parseInt(tar.subarray(at + 124, at + 135).toString(), 8);
  const at = 512 + Math.ceil(size(0) / 512) * 512;
  return tar.subarray(at + 512, at + 512 + size(at)).toString().replace('<head>', () => `<head><script>${host}</script>`);
}

/** Everything a child must see or touch is inside the window, and big enough to touch. */
function problems() {
  const out = [], w = innerWidth, h = innerHeight;
  for (const el of document.querySelectorAll('.btn, .drag, h1, .equation, output, svg.fill, [data-fit]')) {
    const b = el.getBoundingClientRect();
    if (b.left < -1 || b.top < -1 || b.right > w + 1 || b.bottom > h + 1) out.push(`${el.className.baseVal ?? el.className ?? el.tagName} "${el.textContent.slice(0, 20)}" is outside (${[b.left, b.top, b.right, b.bottom].map(Math.round)})`);
    if (el.matches('.btn, .drag') && (b.width < 40 || b.height < 40)) out.push(`"${el.textContent.slice(0, 20)}" is ${Math.round(b.width)}×${Math.round(b.height)}`);
    if (el.matches('svg.fill') && Math.min(b.width, b.height) < 110) out.push(`the drawing is ${Math.round(b.width)}×${Math.round(b.height)}`);
  }
  const boxes = [...document.querySelectorAll('.page > *, .split > *')].filter((e) => !e.matches('.confetti, .overlay')).map((e) => [e, e.getBoundingClientRect()]);
  for (const [a, x] of boxes) for (const [b, y] of boxes) {
    if (a !== b && a.parentNode === b.parentNode && a.compareDocumentPosition(b) & 4 && x.bottom - y.top > 2 && y.bottom - x.top > 2 && x.right - y.left > 2 && y.right - x.left > 2) out.push(`${a.className} covers ${b.className}`);
  }
  const buttons = [...document.querySelectorAll('.btn, .drag')].map((e) => [e, e.getBoundingClientRect()]);
  for (const [a, x] of buttons) for (const [b, y] of buttons) {
    if (a.compareDocumentPosition(b) === 4 && x.bottom - y.top > 2 && y.bottom - x.top > 2 && x.right - y.left > 2 && y.right - x.left > 2) out.push(`"${a.textContent.slice(0, 20)}" covers "${b.textContent.slice(0, 20)}"`);
  }
  return [...new Set(out)];
}

const browser = await chromium.launch();
mkdirSync(`${here}out`, { recursive: true });
let bad = 0;
await Promise.all(readdirSync(packages).filter((f) => f.endsWith('.tar')).map((f) => f.slice(0, -4)).filter((k) => !only || only.includes(k)).reduce((lanes, k, i) => (lanes[i % 3].push(k), lanes), [[], [], []]).map(async (keys) => {
  const context = await browser.newContext();
  for (const key of keys) {
    const tab = await context.newPage(), errors = [], shots = [];
    tab.on('pageerror', (e) => errors.push(e.message));
    const html = page(key);
    for (const [width, height] of SIZES) {
      await tab.setViewportSize({ width, height });
      for (const grade of GRADES) for (const seed of SEEDS) {
        await tab.setContent(html);
        await tab.evaluate((c) => { MDMBridge.permissions.push('speak'); window.MDM.init(c); }, { seed, grade, permissions: ['speak'] });
        await tab.evaluate(() => new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r))));
        for (const p of await tab.evaluate(problems)) errors.push(`${grade} seed ${seed} at ${width}×${height}: ${p}`);
        if (seed === SEEDS[0]) shots.push([grade, width, (await tab.screenshot({ type: 'jpeg', quality: 80 })).toString('base64')]);
      }
    }
    const sheet = await context.newPage();
    await sheet.setViewportSize({ width: 1400, height: 500 });
    await sheet.setContent(`<body style="margin:0;background:#888;display:grid;grid-template-columns:repeat(4,auto);gap:6px;align-items:start">${GRADES.flatMap((g) => shots.filter((s) => s[0] === g)).map((s) => `<img style="height:260px" src="data:image/jpeg;base64,${s[2]}">`).join('')}`);
    await sheet.screenshot({ path: `${here}out/${key}.png`, fullPage: true });
    await sheet.close(); await tab.close();
    if (errors.length) { bad++; console.log(`${key}:\n  ${[...new Set(errors)].slice(0, 8).join('\n  ')}${errors.length > 8 ? `\n  and ${errors.length - 8} more` : ''}`); }
  }
}));
await browser.close();
if (bad) { console.log(`${bad} games don't fit`); process.exit(1); }
console.log('every game fits');
