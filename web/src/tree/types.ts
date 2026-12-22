import type { ComponentType } from 'react';

/** A tab inside a page. `render` is the tab body; cards and sections live inside it. */
export interface TreeTab {
  id: string;
  labelKey: string;
  render?: ComponentType;
  /** Permission needed to see the tab. */
  perm?: string;
}

/** A page in the sidebar. Pages are thin: they only name tabs, and each tab renders cards. */
export interface TreePage {
  id: string;
  labelKey: string;
  icon: ComponentType<{ size?: number }>;
  perm?: string;
  /** Page without tabs. */
  render?: ComponentType;
  tabs?: TreeTab[];
}

export interface TreeGroup {
  id: string;
  /** Section heading in the sidebar; omit for none. */
  labelKey?: string;
  pages: TreePage[];
}
