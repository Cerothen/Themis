import type { AppTree, Role, TreePage } from './types';

const rank: Record<string, number> = { none: 0, viewer: 1, approver: 2, admin: 3 };

/** Whether a guardian with `role` may see something that needs `min`. */
export function allowed(role: string | undefined, min: Role | undefined): boolean {
  return (rank[role ?? 'none'] ?? 0) >= rank[min ?? 'viewer'];
}

export interface SearchEntry {
  path: string[];
  pageId: string;
  tabId?: string;
  label: string;
}

/** Flattens the tree into a "where is this setting?" index. */
export function searchIndex(tree: AppTree): SearchEntry[] {
  const out: SearchEntry[] = [];
  const pages: TreePage[] = [...tree.sidebar, ...tree.unstructured];
  for (const p of pages) {
    out.push({ path: [p.label], pageId: p.id, label: p.label });
    for (const t of p.tabs ?? []) {
      out.push({ path: [p.label, t.label], pageId: p.id, tabId: t.id, label: t.label });
      for (const c of t.cards) {
        out.push({ path: [p.label, t.label, c.label], pageId: p.id, tabId: t.id, label: c.label });
        for (const s of c.sections) {
          out.push({ path: [p.label, t.label, c.label, s.label], pageId: p.id, tabId: t.id, label: s.label });
          for (const i of s.items) {
            if (i.label) out.push({ path: [p.label, t.label, c.label, s.label, i.label], pageId: p.id, tabId: t.id, label: i.label });
          }
        }
      }
    }
  }
  return out;
}

/** Checks ids are unique among siblings, so every option has one address. */
export function validateTree(tree: AppTree): string[] {
  const errors: string[] = [];
  const dup = (ids: string[], where: string) => {
    const seen = new Set<string>();
    for (const id of ids) {
      if (seen.has(id)) errors.push(`duplicate id "${id}" in ${where}`);
      seen.add(id);
    }
  };
  dup([...tree.sidebar, ...tree.unstructured].map((p) => p.id), 'pages');
  for (const p of [...tree.sidebar, ...tree.unstructured]) {
    if (!p.special && !p.tabs?.length) errors.push(`page "${p.id}" has neither tabs nor a special component`);
    dup((p.tabs ?? []).map((t) => t.id), `page ${p.id}`);
    for (const t of p.tabs ?? []) {
      dup(t.cards.map((c) => c.id), `${p.id}/${t.id}`);
      for (const c of t.cards) {
        dup(c.sections.map((s) => s.id), `${p.id}/${t.id}/${c.id}`);
        for (const s of c.sections) dup(s.items.map((i) => i.id), `${p.id}/${t.id}/${c.id}/${s.id}`);
      }
    }
  }
  return errors;
}

export { appTree } from './appTree';
export type * from './types';
