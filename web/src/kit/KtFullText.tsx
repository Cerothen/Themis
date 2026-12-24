import { Tooltip } from '@mantine/core';
import { useEffect, useState } from 'react';
import { ABOVE_WINDOWS } from '../app/themes';
import { PRESS_MS, STAY_MS } from '../lib/press';

const HOVER_MS = 350, MOVED_PX = 10;
const TEXT_INPUTS = ['text', 'search', 'url', 'email', 'tel'];

/** Whether an element ends in "…" because its text doesn't fit. */
function isCut(el: Element): boolean {
  if (el instanceof HTMLInputElement) return TEXT_INPUTS.includes(el.type) && el !== document.activeElement && !!el.value && el.scrollWidth > el.clientWidth + 1;
  if (!(el instanceof HTMLElement)) return false;
  const s = getComputedStyle(el);
  if (s.textOverflow === 'ellipsis' && s.overflowX !== 'visible' && el.scrollWidth > el.clientWidth + 1) return true;
  const clamp = s.getPropertyValue('-webkit-line-clamp');
  return !!clamp && clamp !== 'none' && el.scrollHeight > el.clientHeight + 1;
}

/** The cut-off text at a place: the element there, one it is part of, or its label. */
function cutAt(target: EventTarget | null): HTMLElement | null {
  if (!(target instanceof Element)) return null;
  const near: Element[] = [];
  for (let el: Element | null = target; el && near.length < 4; el = el.parentElement) near.push(el);
  // A text that explains itself already needs no second bubble.
  return ([...near, ...target.children].find((el) => isCut(el) && !el.closest('[title]')) as HTMLElement | undefined) ?? null;
}

/**
 * Shows any text that is cut off with "…" in full: under the mouse, for the keyboard's focus, and
 * on a long press where there is no mouse, from which it stays until something else is touched or
 * its time is up. Once for the whole app, so no text needs its own.
 */
export function KtFullText() {
  const [at, setAt] = useState<{ el: HTMLElement; text: string } | null>(null);
  useEffect(() => {
    /** pressed: letting go must do nothing more. stays: opened by a finger. */
    let timer = 0, from = { x: 0, y: 0 }, pressed = false, stays = false, touched: HTMLElement | null = null;
    // Android and iOS would select the text under the finger instead.
    const selectable = (yes: boolean) => {
      for (const p of ['user-select', '-webkit-user-select', '-webkit-touch-callout']) {
        if (yes) document.documentElement.style.removeProperty(p); else document.documentElement.style.setProperty(p, 'none');
      }
    };
    const hide = () => { clearTimeout(timer); stays = false; setAt(null); };
    /** For what also happens by itself when a finger lets go. */
    const leave = () => { if (!stays) hide(); };
    const letGo = () => {
      if (touched) selectable(true);
      touched = null;
      if (!pressed) clearTimeout(timer);
    };
    const open = (el: HTMLElement) => {
      pressed = stays = true;
      clearTimeout(timer);
      show(el);
      timer = window.setTimeout(hide, STAY_MS);
    };
    const show = (el: HTMLElement) => setAt({ el, text: el instanceof HTMLInputElement ? el.value : el.innerText.trim() });
    const later = (el: HTMLElement, ms: number, then = show) => {
      clearTimeout(timer);
      timer = window.setTimeout(() => { if (el.isConnected) then(el); }, ms);
    };
    const on = {
      pointerover: (e: PointerEvent) => {
        if (e.pointerType === 'touch') return;
        const el = cutAt(e.target);
        hide();
        if (el) later(el, HOVER_MS);
      },
      pointerdown: (e: PointerEvent) => {
        hide();
        pressed = false;
        letGo();
        touched = e.pointerType === 'touch' ? cutAt(e.target) : null;
        from = { x: e.clientX, y: e.clientY };
        if (!touched) return;
        selectable(false);
        later(touched, PRESS_MS, open);
      },
      pointermove: (e: PointerEvent) => { if (e.pointerType === 'touch' && !pressed && Math.hypot(e.clientX - from.x, e.clientY - from.y) > MOVED_PX) clearTimeout(timer); },
      pointerup: (e: PointerEvent) => { if (e.pointerType === 'touch') letGo(); },
      pointercancel: letGo,
      // Letting go after a long press must not press the button as well.
      click: (e: MouseEvent) => { if (pressed) { pressed = false; e.preventDefault(); e.stopPropagation(); } },
      // Some devices have their long press sooner than ours.
      contextmenu: (e: MouseEvent) => {
        if (!touched) return;
        e.preventDefault();
        if (!pressed) open(touched);
      },
      focusin: (e: FocusEvent) => {
        const el = e.target instanceof Element && !(e.target instanceof HTMLInputElement) && e.target.matches(':focus-visible') ? cutAt(e.target) : null;
        if (stays) return;
        if (el) later(el, HOVER_MS); else hide();
      },
      keydown: hide,
      scroll: leave,
    };
    const all = Object.entries(on) as [string, EventListener][];
    for (const [name, f] of all) document.addEventListener(name, f, true);
    document.documentElement.addEventListener('pointerleave', leave);
    return () => {
      letGo();
      clearTimeout(timer);
      for (const [name, f] of all) document.removeEventListener(name, f, true);
      document.documentElement.removeEventListener('pointerleave', leave);
    };
  }, []);
  if (!at) return null;
  // Screen readers get the whole text from the element itself.
  return <Tooltip key={at.text} target={at.el} opened label={at.text} multiline maw="min(420px, 90vw)" zIndex={ABOVE_WINDOWS + 200} aria-hidden data-testid="full-text" style={{ overflowWrap: 'anywhere', whiteSpace: 'pre-line' }} />;
}
