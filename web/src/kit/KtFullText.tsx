import { Tooltip } from '@mantine/core';
import { useEffect, useState } from 'react';
import { ABOVE_WINDOWS } from '../app/themes';

const HOVER_MS = 350, PRESS_MS = 500, MOVED_PX = 10;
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
 * on a long press where there is no mouse. Once for the whole app, so no text needs its own.
 */
export function KtFullText() {
  const [at, setAt] = useState<{ el: HTMLElement; text: string } | null>(null);
  useEffect(() => {
    let timer = 0, from = { x: 0, y: 0 }, pressed = false;
    const hide = () => { clearTimeout(timer); setAt(null); };
    const show = (el: HTMLElement) => setAt({ el, text: el instanceof HTMLInputElement ? el.value : el.innerText.trim() });
    const later = (el: HTMLElement, ms: number, then?: () => void) => {
      clearTimeout(timer);
      timer = window.setTimeout(() => { if (el.isConnected) { show(el); then?.(); } }, ms);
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
        const el = e.pointerType === 'touch' ? cutAt(e.target) : null;
        from = { x: e.clientX, y: e.clientY };
        if (el) later(el, PRESS_MS, () => { pressed = true; });
      },
      pointermove: (e: PointerEvent) => { if (e.pointerType === 'touch' && !pressed && Math.hypot(e.clientX - from.x, e.clientY - from.y) > MOVED_PX) clearTimeout(timer); },
      pointerup: (e: PointerEvent) => { if (e.pointerType === 'touch' && !pressed) clearTimeout(timer); },
      pointercancel: () => { if (!pressed) clearTimeout(timer); },
      // Letting go after a long press must not press the button as well.
      click: (e: MouseEvent) => { if (pressed) { pressed = false; e.preventDefault(); e.stopPropagation(); } },
      contextmenu: (e: MouseEvent) => { if (pressed) e.preventDefault(); },
      focusin: (e: FocusEvent) => {
        const el = e.target instanceof Element && !(e.target instanceof HTMLInputElement) && e.target.matches(':focus-visible') ? cutAt(e.target) : null;
        if (el) later(el, HOVER_MS); else hide();
      },
      keydown: hide,
      scroll: hide,
    };
    const all = Object.entries(on) as [string, EventListener][];
    for (const [name, f] of all) document.addEventListener(name, f, true);
    document.documentElement.addEventListener('pointerleave', hide);
    return () => {
      clearTimeout(timer);
      for (const [name, f] of all) document.removeEventListener(name, f, true);
      document.documentElement.removeEventListener('pointerleave', hide);
    };
  }, []);
  if (!at) return null;
  // Screen readers get the whole text from the element itself.
  return <Tooltip key={at.text} target={at.el} opened label={at.text} multiline maw="min(420px, 90vw)" zIndex={ABOVE_WINDOWS + 200} aria-hidden data-testid="full-text" style={{ overflowWrap: 'anywhere', whiteSpace: 'pre-line' }} />;
}
