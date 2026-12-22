// Builds the child's pages into ../core/web, which the program carries. Texts come from the
// Android app, so both apps say the same; texts.yaml adds what only Windows needs.
import { build } from 'esbuild';
import { XMLParser } from 'fast-xml-parser';
import { copyFileSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { parse } from 'yaml';

const here = fileURLToPath(new URL('.', import.meta.url));
const root = `${here}../../../`, out = `${here}../core/web`;
const xml = new XMLParser({ ignoreAttributes: false, trimValues: false, processEntities: true });
/** Android's escapes in a string resource. */
const plain = (s) => String(s).replace(/\\n/g, '\n').replace(/\\(['"@?\\])/g, '$1');
const own = parse(readFileSync(`${here}texts.yaml`, 'utf8'));

const sources = ['src/app.tsx', 'src/play.tsx', 'src/kit.tsx', 'src/pages.tsx', 'src/signin.tsx'].map((f) => readFileSync(here + f, 'utf8'));
const go = readdirSync(`${here}../core`).filter((f) => f.endsWith('.go') && !f.endsWith('_test.go')).map((f) => readFileSync(`${here}../core/${f}`, 'utf8')).join('\n');
const known = new Set(Object.keys(own));
const texts = {};
for (const [lang, dir] of [['en', 'values'], ['fr', 'values-fr'], ['de', 'values-de'], ['it', 'values-it']]) {
  const list = xml.parse(readFileSync(`${root}agents/android/app/src/main/res/${dir}/strings.xml`, 'utf8')).resources.string;
  texts[lang] = Object.fromEntries(list.map((s) => [s['@_name'], plain(s['#text'] ?? '')]));
  for (const k of Object.keys(texts[lang])) known.add(k);
  for (const [k, v] of Object.entries(own)) {
    if (!v[lang]) throw new Error(`texts.yaml: ${k} has no ${lang}`);
    texts[lang][k] = v[lang];
  }
}
// Every text named in the pages or by the agent has to exist.
const used = new Set(sources.concat(go).flatMap((s) => [...s.matchAll(/\b(?:t|tell|text)\(\s*'?"?([a-z][a-z0-9_]*)['"]/g)].map((m) => m[1])));
for (const s of sources) for (const m of s.matchAll(/'((?:why|kind|mode|data)_[a-z_]+)'/g)) used.add(m[1]);
const missing = [...used].filter((k) => !known.has(k));
if (missing.length) throw new Error(`no such text: ${missing.join(', ')}`);

mkdirSync(out, { recursive: true });
await build({
  entryPoints: [`${here}src/app.tsx`, `${here}src/app.css`], outdir: out, bundle: true, minify: true, format: 'iife', target: 'chrome109',
  jsx: 'automatic', jsxImportSource: 'preact', loader: { '.json': 'json' }, legalComments: 'none', logLevel: 'warning',
});
writeFileSync(`${out}/texts.json`, JSON.stringify(texts));
copyFileSync(`${root}shared/games/host.js`, `${out}/host.js`);
writeFileSync(`${out}/index.html`, '<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title></title><link rel="stylesheet" href="app.css"><div id="app"></div><script src="app.js"></script>\n');
