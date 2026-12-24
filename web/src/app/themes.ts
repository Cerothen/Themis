import { Button, Card, createTheme, InputWrapper, Loader, Modal, NavLink, Popover, Tooltip, type MantineColorScheme, type MantineColorsTuple } from '@mantine/core';
import { generateColors } from '@mantine/colors-generator';
import { useSyncExternalStore } from 'react';
import { loaders } from '../brand/Brand';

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

/** The product's main colour and the darker coral of its accent, light to dark (shared/brand). */
const own: Record<'main' | 'clay', MantineColorsTuple> = {
  main: ['#e6f4f2', '#c8e6e1', '#9dd2ca', '#6dbab0', '#3fa196', '#14827a', '#0a6b63', '#08584f', '#07493f', '#073f3b'],
  clay: ['#fff0ea', '#ffdccf', '#ffbba3', '#ff9c78', '#f77f52', '#d8602f', '#b84a24', '#9a3c1b', '#7e3116', '#652711'],
};

/** Greys of the dark theme in the product's colour: text, borders, fields and cards. */
const NIGHT: MantineColorsTuple = ['#e3efec', '#c6d9d5', '#96b2ad', '#6f8f8a', '#1f514c', '#174641', '#0f3a36', '#0a312e', '#062824', '#041d1a'];

/** Selectable themes: four in the product's own colours, then plain and coloured ones. */
export const THEMES: ThemeDef[] = [
  { id: 'temple', name: 'Temple', scheme: 'light', primary: 'main', page: '#f8f4e9', surface: '#fffdf7' },
  { id: 'nightfall', name: 'Nightfall', scheme: 'dark', primary: 'main', page: '#052522', surface: '#0a312e' },
  { id: 'marble', name: 'Marble', scheme: 'light', primary: 'main', page: '#edf4f2', surface: '#ffffff' },
  { id: 'terracotta', name: 'Terracotta', scheme: 'light', primary: 'clay', page: '#faeee6', surface: '#fffaf6' },
  { id: 'dark', name: 'Dark', scheme: 'dark', primary: 'main', page: '#1a1b1e', surface: '#25262b' },
  { id: 'light', name: 'Light', scheme: 'light', primary: 'main', page: '#f8f9fa', surface: '#ffffff' },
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

/** Who has chosen none gets the product's own, light or dark like the rest of their device. */
export const themeById = (id: string | undefined, dark = false): ThemeDef => THEMES.find((t) => t.id === id) ?? THEMES[dark ? 1 : 0];

const SYSTEM = 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif';
const HEADING = `"Brand Heading", ${SYSTEM}`;

/** Windows go up to 1000 (KtConfirm). Lists, menus and hints open from them, so they lie above. */
export const ABOVE_WINDOWS = 1100;

/** Mantine theme for a ThemeDef, with the server's own colour (#rrggbb) for buttons and links if it has one. Colours the app draws itself use the CSS variables below. */
export const mantineTheme = (t: ThemeDef, brand = '', ownLogo = false) => {
  const colors = t.id === 'nightfall' ? { ...own, dark: NIGHT } : own;
  return createTheme({
    ...(brand ? { colors: { ...colors, brand: generateColors(brand) }, primaryColor: 'brand', autoContrast: true }
      : { colors, primaryColor: t.primary, ...(t.primary in own ? { primaryShade: { light: 6, dark: 5 } } : {}) }),
    // The same corners and weights as in the device apps (docs/spec/branding.md).
    defaultRadius: 'md',
    radius: { md: '10px', lg: '16px' },
    headings: { fontFamily: HEADING, fontWeight: '600' },
    fontFamily: SYSTEM,
    components: {
      Button: Button.extend({ styles: { label: { fontWeight: 600 } } }),
      Card: Card.extend({ defaultProps: { radius: 'lg' } }),
      Modal: Modal.extend({ defaultProps: { radius: 'lg' }, styles: { title: { fontFamily: HEADING, fontWeight: 600 } } }),
      NavLink: NavLink.extend({ styles: { root: { borderRadius: 'var(--mantine-radius-md)' } } }),
      // The family belongs to the product's logo; a server with its own logo gets dots.
      Loader: Loader.extend({ defaultProps: { loaders, type: ownLogo ? 'dots' : 'family' } }),
      // A hint stands below its field: above it, it would push the field out of line with the ones beside it.
      InputWrapper: InputWrapper.extend({ defaultProps: { inputWrapperOrder: ['label', 'input', 'description', 'error'] } }),
      Popover: Popover.extend({ defaultProps: { zIndex: ABOVE_WINDOWS } }), // selects, menus and date pickers too
      Tooltip: Tooltip.extend({ defaultProps: { zIndex: ABOVE_WINDOWS } }),
    },
  });
};

/** Sets the page and surface colours (Mantine paints cards, header and sidebar with --mantine-color-body). */
export function applyThemeVars(t: ThemeDef, root: HTMLElement = document.documentElement) {
  root.style.setProperty('--mantine-color-body', t.surface);
  root.style.setProperty('--themis-page', t.page);
  // Mantine makes these nearly black from a colour as deep as ours.
  const tint = t.scheme === 'dark' ? { '': 'rgba(63, 161, 150, .2)', '-hover': 'rgba(63, 161, 150, .3)', '-color': own.main[1] } : { '': '', '-hover': '', '-color': '' };
  for (const [k, v] of Object.entries(tint)) root.style.setProperty(`--mantine-color-main-light${k}`, v); // an empty value takes it off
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
