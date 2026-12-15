import type { ComponentType } from 'react';
import type { TablerIcon } from '@tabler/icons-react';

export type Role = 'viewer' | 'approver' | 'admin';

/** A leaf inside a section: a control, input, information, table or custom element. */
export type TreeItem =
  | { kind: 'info'; id: string; label: string; description?: string; feature?: string; role?: Role }
  | { kind: 'custom'; id: string; label?: string; component: ComponentType; feature?: string; role?: Role };

export interface TreeSection {
  id: string;
  label: string;
  items: TreeItem[];
}

export interface TreeCard {
  id: string;
  label: string;
  description?: string;
  sections: TreeSection[];
}

export interface TreeTab {
  id: string;
  label: string;
  role?: Role;
  cards: TreeCard[];
}

/** A page is either built from tabs/cards/sections, or a special page with its own component. */
export type TreePage = {
  id: string;
  label: string;
  description?: string;
  icon: TablerIcon;
  role?: Role;
} & ({ special: ComponentType; tabs?: never } | { tabs: TreeTab[]; special?: never });

export interface AppTree {
  sidebar: TreePage[];
  /** Same structure, not shown in the sidebar (reached from other pages). */
  unstructured: TreePage[];
}
