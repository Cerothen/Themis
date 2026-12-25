import type { ComponentChildren } from 'preact';
import { useEffect, useState } from 'preact/hooks';
import { LOOK, MAIN, scene, sceneColor } from '../../../../shared/brand/look.ts';
import { key, type View } from './kit.tsx';

/** What the server shows in place of the product's own look (rules.Branding). */
export type Look = NonNullable<View['brand']>;
const NONE: Look = { name: '', logo: '', wordmark: '', color: '', background: '', picture: '' };
let look = NONE;
const { mark, wordmark, colors } = LOOK;
const picture = (hash: string) => `/api/avatar/${hash}?k=${key}`;

/** Paints every page in the server's colour, or the product's. */
export function wear(b?: Look | null) {
  if (b && b.color === look.color && document.documentElement.style.length) { look = b; return; }
  look = b ?? NONE;
  const main = look.color || MAIN, css = document.documentElement.style;
  for (const role of Object.keys(LOOK.mix.page)) css.setProperty(`--${role}`, sceneColor(role, 'page', main));
  const fill = sceneColor('fill', 'page', main), light = [1, 3, 5].reduce((n, i, k) => n + parseInt(fill.slice(i, i + 2), 16) * [0.3, 0.59, 0.11][k], 0);
  css.setProperty('--accent', colors.accent);
  css.setProperty('--on', light > 165 ? '#000' : '#fff');
}
wear();

export function Logo({ size, waiting }: { size: number; waiting?: boolean }) {
  if (look.logo) return <img class={waiting ? 'breathe' : ''} src={picture(look.logo)} alt="" width={size} height={size} style={{ objectFit: 'contain' }} />;
  return (
    <svg viewBox="48 40 416 432" height={size} aria-hidden="true">
      <path fill={sceneColor('temple', 'dark', look.color)} fill-rule="evenodd" d={mark.roof + mark.left + mark.right + mark.base} />
      <path fill={colors.accent} d={mark.child} />
      {waiting && <g fill={colors.accent}>{mark.waves.map((d) => <path key={d} class="wave" d={d} />)}</g>}
    </svg>
  );
}

/** Logo and name: the server's wordmark, the product's, or plain letters. */
export function Brand() {
  const name = look.name || LOOK.name;
  return (
    <span class="brand">
      <Logo size={30} />
      {look.wordmark ? <img class="wordmark" src={picture(look.wordmark)} alt={name} /> : name !== LOOK.name ? name : (
        <svg class="wordmark" viewBox={`0 0 ${wordmark.w} ${wordmark.h}`} role="img" aria-label={name}><path fill={colors.paper} d={wordmark.main} /><path fill={colors.accent} d={wordmark.dot} /></svg>
      )}
    </span>
  );
}

/** The background that Settings > Branding chose, behind pages that hold little else. */
export function Scene() {
  const tall = '(max-aspect-ratio: 1/1)', [upright, setUpright] = useState(matchMedia(tall).matches);
  useEffect(() => { const m = matchMedia(tall), turn = () => setUpright(m.matches); m.addEventListener('change', turn); return () => m.removeEventListener('change', turn); }, []);
  if (look.background === 'plain') return null;
  if (look.background === 'picture') return look.picture ? <img class="scene" src={picture(look.picture)} alt="" /> : null;
  const of = scene(look.background === 'blocks' ? 'blocks' : upright ? 'hillTall' : 'hillWide'), color = (role: string) => sceneColor(role, 'dark', look.color);
  return (
    <svg class="scene" viewBox={`0 0 ${of.w} ${of.h}`} preserveAspectRatio="xMidYMax slice" aria-hidden="true">
      {of.items.filter((i) => !look.logo || !i.own).map((i, n) => (i.f
        ? <path key={n} fill={color(i.f)} fill-rule={i.own ? 'evenodd' : undefined} d={i.d} />
        : <path key={n} fill="none" stroke={color(i.s!)} stroke-width={i.w} d={i.d} />))}
    </svg>
  );
}

/** A page with little on it: one card in front of the background. */
export function Stage({ children, center }: { children: ComponentChildren; center?: boolean }) {
  return <><Scene /><main class={`narrow ${center ? 'center' : ''}`}><section class="card">{children}</section></main></>;
}

/** While something starts or connects. */
export function Waiting({ children }: { children?: ComponentChildren }) {
  return <div class="waiting" role="status"><Logo size={84} waiting /><p class="big">{children}</p></div>;
}

/** The small sign of waiting: the family hops. With a logo of the server's own it is a plain wheel. */
export function Wheel({ label }: { label: string }) {
  if (look.logo) return <span class="wheel" role="status" aria-label={label} />;
  return <svg class="family" viewBox="72 160 368 296" fill="currentColor" role="status" aria-label={label}>{[mark.left, mark.child, mark.right].map((d) => <path key={d} class="hop" d={d} />)}</svg>;
}
