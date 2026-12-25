// Builds every game into a package (docs/spec/game-packages.md) for the server to carry:
// ../server/internal/games/builtin/<key>.tar. `--watch` isn't needed: a build takes a second.
// Names, grades and categories come from shared/games/registry.yaml.
import { build } from 'esbuild';
import { createHash } from 'node:crypto';
import { existsSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { parse } from 'yaml';

const here = fileURLToPath(new URL('.', import.meta.url));
const out = `${here}../server/internal/games/builtin`;
const GRADES = ['JK', 'SK', 'G1', 'G2', 'G3', 'G4', 'G5', 'G6', 'G7', 'G8'];
const registry = parse(readFileSync(`${here}../shared/games/registry.yaml`, 'utf8')).games;

const games = registry.filter((g) => existsSync(`${here}src/games/${g.key}/index.tsx`));
const result = await build({
  entryPoints: Object.fromEntries(games.map((g) => [g.key, `start:${g.key}`])),
  plugins: [{
    name: 'start',
    setup(b) {
      b.onResolve({ filter: /^start:/ }, (a) => ({ path: a.path.slice(6), namespace: 'start' }));
      b.onLoad({ filter: /.*/, namespace: 'start' }, (a) => ({
        contents: `import g from './src/games/${a.path}/index.tsx'; import { run } from './src/kit/run.tsx'; run(g);`, resolveDir: here, loader: 'ts',
      }));
    },
  }],
  // Not minified: people download these games, change them and upload them again.
  // The oldest version of the game spec, so that every device has games. tsconfig.json has the same
  // for the library functions, which esbuild doesn't replace.
  target: ['es2018', 'chrome64'], bundle: true, minify: false, charset: 'utf8', write: false, metafile: true, outdir: 'out', format: 'iife', legalComments: 'none',
  jsx: 'automatic', jsxImportSource: 'preact', loader: { '.json': 'json' }, logLevel: 'warning',
});
const read = (name) => result.outputFiles.find((f) => f.path.replaceAll('\\', '/').endsWith(`/out/${name}`)).text;

/**
 * clamp() and min() came with Chrome 79. An older one drops the whole declaration, so each gets one
 * before it with the smallest size, which fits every screen.
 */
const oldSizes = (css) => css.replace(/([{;])([\w-]+:[^{};]*?\b(?:clamp|min)\([^{};]*)/g, (_, start, rule) => `${start}${rule.replace(/\b(?:clamp|min)\(([^,]+),[^)]*\)/g, '$1')};${rule}`);

/** A plain .tar with no times or owners in it, so the same sources always give the same bytes. */
function tar(files) {
  const parts = [];
  for (const [name, content] of files) {
    const data = Buffer.from(content), head = Buffer.alloc(512);
    head.write(name); head.write('0000644\0', 100); head.write('0000000\0', 108); head.write('0000000\0', 116);
    head.write(data.length.toString(8).padStart(11, '0') + '\0', 124); head.write('00000000000\0', 136);
    head.write('        ', 148); head.write('0', 156); head.write('ustar\0' + '00', 257);
    head.write(head.reduce((a, b) => a + b, 0).toString(8).padStart(6, '0') + '\0 ', 148);
    parts.push(head, data, Buffer.alloc((512 - (data.length % 512)) % 512));
  }
  return Buffer.concat([...parts, Buffer.alloc(1024)]);
}

mkdirSync(out, { recursive: true });
for (const f of readdirSync(out)) if (f.endsWith('.tar')) rmSync(`${out}/${f}`);
let size = 0;
for (const g of games) {
  const js = read(`${g.key}.js`), css = oldSizes(read(`${g.key}.css`));
  const html = `<!DOCTYPE html>\n<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,user-scalable=no"><title>${g.name}</title><style>${css}</style></head><body><div id="app"></div><script>${js.replaceAll('</script', '<\\/script')}</script></body></html>\n`;
  const manifest = {
    specVersion: '3.0', id: `builtin-${g.key.replaceAll('_', '-')}`, name: g.name, version: '', kind: 'LEARNING', replay: 'EXACT', minSecondsPerPuzzle: 0, ecmaVersion: 2018,
    supportedGrades: GRADES.filter((_, i) => i - 1 >= g.gradeMin && i - 1 <= g.gradeMax),
    requiresAudio: /^ {2}audio: true/m.test(readFileSync(`${here}src/games/${g.key}/index.tsx`, 'utf8')), permissions: ['speak', 'vibrate'],
  };
  // The picture where children pick a game, drawn by preview.mjs.
  const picture = `${here}src/games/${g.key}/preview.webp`, preview = existsSync(picture) ? readFileSync(picture) : null;
  if (preview) manifest.preview = 'preview.webp';
  // Any change makes a new version, so a replay always finds the one that was played.
  manifest.version = createHash('sha256').update(html + JSON.stringify(manifest)).update(preview ?? '').digest('hex').slice(0, 12);
  const packed = tar([['manifest.json', JSON.stringify(manifest, null, 2)], ['index.html', html], ...(preview ? [['preview.webp', preview]] : [])]);
  writeFileSync(`${out}/${g.key}.tar`, packed);
  size += packed.length;
}
console.log(`${games.length} of ${registry.length} games, ${Math.round(size / 1024)} KB`);
