import look from './look.json';

// The product's own look (docs/spec/branding.md), for the web app and the pages of the Windows and iPhone apps.

export const LOOK = look;
export const MAIN = look.colors.main;

type Part = { d: string; f?: string; s?: string; w?: number; own?: boolean };
export interface Scene { w: number; h: number; items: Part[] }
/** Colours of a light or dark scene, or of the pages of the device apps. */
export type Scheme = keyof typeof look.mix;

const rgb = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
/** A colour moved towards another one by a share of the way. */
export const blend = (from: string, to: string, share: number) =>
  `#${rgb(from).map((v, i) => Math.round(v + (rgb(to)[i] - v) * share).toString(16).padStart(2, '0')).join('')}`;

/** The colour of a part of a scene, made from the main colour in use. */
export function sceneColor(role: string, scheme: Scheme, main = MAIN): string {
  if (role === 'accent') return look.colors.accent;
  const [to, share] = (look.mix[scheme] as unknown as Record<string, [keyof typeof look.colors, number]>)[role];
  return blend(main || MAIN, look.colors[to], share);
}
export const scene = (name: keyof typeof look.scenes) => look.scenes[name] as Scene;
