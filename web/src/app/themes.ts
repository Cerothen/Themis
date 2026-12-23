import { createTheme, InputWrapper, Popover, Tooltip, type MantineColorScheme } from '@mantine/core';
import { generateColors } from '@mantine/colors-generator';
import { useSyncExternalStore } from 'react';

export interface ThemeDef {
  id: string;
  name: string;
  scheme: Exclude<MantineColorScheme, 'auto'>;
  /** Mantine palette used for buttons and links. */
  primary: string;
  /** Page background and card/header/sidebar surface. */
  page: string;
  surface: string;
}

/** Selectable themes: the two originals plus ten more (5 dark, 5 light). */
export const THEMES: ThemeDef[] = [
  { id: 'dark', name: 'Dark', scheme: 'dark', primary: 'blue', page: '#1a1b1e', surface: '#25262b' },
  { id: 'light', name: 'Light', scheme: 'light', primary: 'blue', page: '#f8f9fa', surface: '#ffffff' },
  { id: 'midnight', name: 'Midnight', scheme: 'dark', primary: 'indigo', page: '#0b1020', surface: '#131a2e' },
  { id: 'graphite', name: 'Graphite', scheme: 'dark', primary: 'gray', page: '#161616', surface: '#202020' },
  { id: 'forest', name: 'Forest', scheme: 'dark', primary: 'green', page: '#0f1a14', surface: '#16261d' },
  { id: 'plum', name: 'Plum', scheme: 'dark', primary: 'grape', page: '#1a1020', surface: '#25182d' },
  { id: 'ember', name: 'Ember', scheme: 'dark', primary: 'orange', page: '#1c1210', surface: '#2a1b17' },
  { id: 'paper', name: 'Paper', scheme: 'light', primary: 'dark', page: '#f4f1ea', surface: '#fffdf8' },
  { id: 'sky', name: 'Sky', scheme: 'light', primary: 'cyan', page: '#eef6fb', surface: '#ffffff' },
  { id: 'sage', name: 'Sage', scheme: 'light', primary: 'teal', page: '#eef3ee', surface: '#fbfdfb' },
  { id: 'sand', name: 'Sand', scheme: 'light', primary: 'yellow', page: '#f6f0e4', surface: '#fffcf5' },
  { id: 'rose', name: 'Rose', scheme: 'light', primary: 'pink', page: '#fbeff1', surface: '#fffafb' },
];

export const themeById = (id: string | undefined): ThemeDef => THEMES.find((t) => t.id === id) ?? THEMES[0];

/** Windows go up to 1000 (KtConfirm). Lists, menus and hints open from them, so they lie above. */
export const ABOVE_WINDOWS = 1100;

/** Mantine theme for a ThemeDef, with the server's own colour (#rrggbb) for buttons and links if it has one. Colours the app draws itself use the CSS variables below. */
export const mantineTheme = (t: ThemeDef, brand = '') =>
  createTheme({
    ...(brand ? { colors: { brand: generateColors(brand) }, primaryColor: 'brand', autoContrast: true } : { primaryColor: t.primary }),
    defaultRadius: 'md',
    fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif',
    components: {
      // A hint stands below its field: above it, it would push the field out of line with the ones beside it.
      InputWrapper: InputWrapper.extend({ defaultProps: { inputWrapperOrder: ['label', 'input', 'description', 'error'] } }),
      Popover: Popover.extend({ defaultProps: { zIndex: ABOVE_WINDOWS } }), // selects, menus and date pickers too
      Tooltip: Tooltip.extend({ defaultProps: { zIndex: ABOVE_WINDOWS } }),
    },
  });

/** Sets the page and surface colours (Mantine paints cards, header and sidebar with --mantine-color-body). */
export function applyThemeVars(t: ThemeDef, root: HTMLElement = document.documentElement) {
  root.style.setProperty('--mantine-color-body', t.surface);
  root.style.setProperty('--themis-page', t.page);
}

let previewed: string | null = null;
const watchers = new Set<() => void>();
/** Shows a theme without saving it; null goes back to the person's own. */
export function previewTheme(id: string | null) {
  if (id === previewed) return;
  previewed = id;
  watchers.forEach((f) => f());
}
export const usePreviewedTheme = () => useSyncExternalStore((f) => { watchers.add(f); return () => { watchers.delete(f); }; }, () => previewed);
