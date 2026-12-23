import GithubSlugger from 'github-slugger';
import MiniSearch from 'minisearch';

/**
 * The documents of docs/, built into the app so that they always fit this version. They are named by
 * their path below docs/, such as guide/schedules.md.
 */
const ROOT = '../../../docs/';
const files = import.meta.glob(['../../../docs/guide/*.md', '../../../docs/spec/*.md', '!../../../docs/spec/custom-games-source*.md'], { query: '?raw', import: 'default' }) as Record<string, () => Promise<string>>;
const pictures = import.meta.glob('../../../docs/guide/images/*.webp', { query: '?url', import: 'default', eager: true }) as Record<string, string>;

export const HOME = 'guide/index.md';
export const docExists = (path: string) => ROOT + path in files;
export const loadDoc = (path: string): Promise<string> => files[ROOT + path]?.() ?? Promise.reject(new Error(path));

/** Where a help link leads: a document of the guide, with or without a heading. */
export interface Target { path: string; hash: string }
/** `schedules.md#windows` in the guide. */
export const target = (to: string): Target => {
  const [file, hash = ''] = to.split('#');
  return { path: file ? `guide/${file}` : HOME, hash };
};
export const helpHref = ({ path, hash }: Target) => `/help/${path}${hash ? `#${hash}` : ''}`;

/** What a link or picture in a document leads to. */
export function resolve(from: string, href: string): { doc?: Target; url?: string } {
  if (/^[a-z][a-z+.-]*:/i.test(href)) return { url: href };
  const at = new URL(href, `https://docs/${from}`);
  const path = decodeURIComponent(at.pathname.slice(1));
  if (docExists(path)) return { doc: { path, hash: at.hash.slice(1) } };
  return { url: pictures[ROOT + path] };
}

export interface Section { id: string; path: string; hash: string; title: string; heading: string; text: string }

/** Cuts a document at its headings. */
export function sections(path: string, text: string): Section[] {
  const slug = new GithubSlugger();
  const out: Section[] = [];
  let code = false, title = '';
  for (const line of text.split('\n')) {
    if (/^\s*```/.test(line)) code = !code;
    const h = code ? null : /^(#{1,6})\s+(.*?)\s*#*$/.exec(line);
    if (h) {
      const heading = h[2].replace(/[`*]|\[([^\]]*)\]\([^)]*\)/g, '$1');
      const hash = slug.slug(heading);
      title ||= heading;
      out.push({ id: `${path}#${hash}`, path, hash, title, heading, text: '' });
    } else if (out.length) out[out.length - 1].text += `${line}\n`;
  }
  return out;
}

/** A document's text without its markup, for the search and its results. */
export const plain = (md: string) => md.replace(/!\[[^\]]*\]\([^)]*\)/g, ' ').replace(/\[([^\]]*)\]\([^)]*\)/g, '$1').replace(/```\w*|^\s*[-*>]\s|[*`|]|:?-{3,}:?/gm, ' ').replace(/\s+/g, ' ').trim();

let index: Promise<{ find: (q: string) => Section[] }> | undefined;
/** Searches the guide; the documents are fetched at the first search. */
export function searchIndex() {
  index ??= (async () => {
    const guide = Object.keys(files).map((f) => f.slice(ROOT.length)).filter((p) => p.startsWith('guide/'));
    const all = (await Promise.all(guide.map(async (p) => sections(p, await loadDoc(p))))).flat().map((s) => ({ ...s, text: plain(s.text) }));
    const byId = new Map(all.map((s) => [s.id, s]));
    const mini = new MiniSearch<Section>({ fields: ['heading', 'title', 'text'], searchOptions: { boost: { heading: 4, title: 2 }, prefix: true, fuzzy: 0.15, combineWith: 'AND' } });
    mini.addAll(all);
    return { find: (q: string) => mini.search(q).slice(0, 20).map((r) => byId.get(r.id as string)!) };
  })();
  index.catch(() => { index = undefined; });
  return index;
}
