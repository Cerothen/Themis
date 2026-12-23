import { describe, expect, it } from 'vitest';
import { documents, gameHeadings } from '../../scripts/reference.mjs';
import en from '../locales/en.json';
import { appTree } from '../tree/appTree';
import { docExists, loadDoc, resolve, sections, target } from './docs';
import games from './games.json';
import { EDITOR_HELP, gameHelp, PAGE_HELP, WINDOW_HELP } from './topics';

const files = Object.keys(import.meta.glob('../../../docs/guide/*.md', { query: '?raw' })).map((f) => f.replace('../../../docs/', ''));
const sources = import.meta.glob('../**/*.{ts,tsx}', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
const headings = async (path: string) => new Set(sections(path, await loadDoc(path)).map((s) => s.hash));

describe('help', () => {
  it('has a document and heading for every page, tab, editor and window', async () => {
    const pages = appTree.flatMap((g) => g.pages).flatMap((p) => (p.tabs?.length ? p.tabs.map((t) => `${p.id}/${t.id}`) : [p.id])).filter((p) => p !== 'help');
    expect(pages.filter((p) => !PAGE_HELP[p])).toEqual([]);
    const missing: string[] = [];
    for (const to of [...Object.values(PAGE_HELP), ...Object.values(EDITOR_HELP), ...Object.values(WINDOW_HELP)]) {
      const { path, hash } = target(to);
      if (!docExists(path) || (hash && !(await headings(path)).has(hash))) missing.push(to);
    }
    expect(missing).toEqual([]);
  });

  it('opens the section of a built-in game from its window (npm run docs)', async () => {
    expect(games).toEqual(gameHeadings());
    const at = await headings('guide/built-in-games.md');
    expect(Object.keys(games).filter((key) => !at.has(target(gameHelp(key)!).hash))).toEqual([]);
    expect(gameHelp('an-uploaded-one')).toBeUndefined();
  });

  it('has no dead link or picture in the guide', async () => {
    const dead: string[] = [];
    for (const from of files) {
      const text = (await loadDoc(from)).replace(/```[\s\S]*?```/g, '');
      for (const [, bang, href] of text.matchAll(/(!?)\[[^\]]*\]\(([^)\s]+)\)/g)) {
        const { doc, url } = resolve(from, href);
        const ok = bang ? !!url : doc ? !doc.hash || (await headings(doc.path)).has(doc.hash) : !!url;
        if (!ok) dead.push(`${from}: ${href}`);
      }
    }
    expect(dead).toEqual([]);
  });

  it('names every document in the contents', async () => {
    const contents = await loadDoc('guide/index.md');
    expect(files.filter((f) => f !== 'guide/index.md' && !contents.includes(`](${f.slice(6)})`))).toEqual([]);
  });

  it('has the current reference pages (npm run docs)', async () => {
    for (const [path, text] of Object.entries(documents())) expect(await loadDoc(path.slice(5)), path).toBe(text);
  });

  it('explains every field that asks for it, and nothing else', () => {
    const code = Object.entries(sources).filter(([f]) => !f.includes('.test.')).map(([, s]) => s).join('\n');
    const dead = Object.keys(en.info).filter((id) => !new RegExp(`['"\`.]${id}['"\`]`).test(code));
    expect(dead).toEqual([]);
  });
});
