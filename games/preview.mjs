// Draws the small picture of each built-in game that children see where they pick a game:
// `npm run preview [-- game,game]` after a build. Writes src/games/<key>/preview.webp, which the
// next build packs. Only for a new game or a new look; the pictures are kept in the repository.
import { readdirSync, writeFileSync } from 'node:fs';
import { chromium } from 'playwright-core';
import { fileURLToPath } from 'node:url';
import { page } from './page.mjs';

const here = fileURLToPath(new URL('.', import.meta.url));
const only = process.argv[2]?.split(',');
/** 4 by 3, with the bottom quarter free for the name, and small enough that the pieces of a game are large in it. */
const WIDTH = 400, HEIGHT = 300;
/**
 * How each game looks best. By default the finished round of grade 2, without words around it;
 * `open` is the round before it is played. `css` moves in on the part that matters.
 */
const LOOKS = {
  animal_sort: { grade: 'G1', open: true, css: '.below { display: none !important }' },
  arithmetic: { css: '.stage { transform: scale(1.15) }' },
  cannon: { css: '.stage { transform: scale(1.12) }' },
  food_chain: { css: '.stage { transform: translateY(12%) }' },
  lab: { grade: 'SK', seed: '3' },
  make_way: { grade: 'G2', open: true, css: '.below { display: none !important }' },
  measurement: { grade: 'G1', seed: '3' },
  missing_number: { grade: 'G1', css: '.stage { transform: scale(1.05) }' },
  patterns: { grade: 'JK', css: '.stage { transform: scale(1.2) }' },
  sentences: { css: '.stage { transform: scale(1.05) }' },
  spot_difference: { grade: 'G1', open: true, seed: '4', css: '.tally { display: none !important }' },
  tangram: { grade: 'SK', open: true },
  spelling: { css: '.stage { transform: scale(0.86) }' },
  timing: { css: '.stage { transform: scale(1.45); transform-origin: 97% 92% }' },
  word_problems: { grade: 'JK', seed: '12' },
};
/** A backdrop for each, so that neighbours in the grid are told apart from afar. */
const BACKDROPS = ['#14507a', '#5a3a86', '#0d6158', '#7a3b52', '#2f5d2f', '#7a4a1e'];

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM_PATH || undefined });
const context = await browser.newContext({ viewport: { width: WIDTH, height: HEIGHT }, deviceScaleFactor: 2 });
const encoder = await context.newPage();
const keys = readdirSync(`${here}../server/internal/games/builtin`).filter((f) => f.endsWith('.tar')).map((f) => f.slice(0, -4));
await Promise.all(keys.map(async (key, i) => {
  if (only && !only.includes(key)) return;
  const { grade = 'G2', seed = '7', open = false, css = '' } = LOOKS[key] ?? {};
  const colour = BACKDROPS[i % BACKDROPS.length];
  const tab = await context.newPage();
  await tab.setContent(page(key));
  await tab.evaluate((c) => window.MDM.init(c), { seed, grade, permissions: [], replayMode: !open, accessibilityPrefs: { reducedMotion: true } });
  await tab.addStyleTag({ content: `.head, .tabs, .note, .page > .btn { display: none !important } .split > .controls { display: none !important } .page { padding: 14px 14px 74px !important; background: none !important } .off, .locked *, :disabled { opacity: 1 !important } body { background: radial-gradient(circle at 50% 35%, ${colour}, color-mix(in srgb, ${colour} 45%, black)) !important } ${css}` });
  await tab.waitForTimeout(400);
  const png = (await tab.screenshot({ animations: 'disabled' })).toString('base64');
  await tab.close();
  const webp = await encoder.evaluate(async (b64) => {
    const img = new Image();
    img.src = `data:image/png;base64,${b64}`;
    await img.decode();
    const c = document.createElement('canvas');
    c.width = 480; c.height = 360;
    const g = c.getContext('2d');
    g.imageSmoothingQuality = 'high';
    g.drawImage(img, 0, 0, c.width, c.height);
    return c.toDataURL('image/webp', 0.85).split(',')[1];
  }, png);
  writeFileSync(`${here}src/games/${key}/preview.webp`, Buffer.from(webp, 'base64'));
}));
await browser.close();
