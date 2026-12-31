import type { ComponentChildren, JSX } from 'preact';
import { useEffect, useRef, useState } from 'preact/hooks';
import { calculate, calculatorKeys, formatNumber } from './calculator';
import { haptic } from './host';
import { read } from './read';

export const COLORS = ['#ffc857', '#8bd17c', '#8fb8ff', '#ff8fb1', '#c3a6ff', '#ff9f5a'];

/** Joins class names, leaving out the false ones. */
export const cx = (...names: (string | false | null | undefined)[]) => names.filter(Boolean).join(' ');

export function Button({ onTap, disabled, kind, children, label }: { onTap: () => void; disabled?: boolean; kind?: string; children: ComponentChildren; label?: string }) {
  return <button type="button" class={cx('btn', kind)} disabled={disabled} aria-label={label} onClick={() => { haptic('LIGHT'); onTap(); }}>{children}</button>;
}

/** A board and its controls: side by side on a wide screen, the controls below on a tall one. */
export function Split({ board, children }: { board: ComponentChildren; children: ComponentChildren }) {
  return <div class="split"><div class="board">{board}</div><div class="controls">{children}</div></div>;
}

/** A drawing of w by h units, as large as its place allows. */
export function Svg({ w, h, children, label, ...rest }: { w: number; h: number; children: ComponentChildren; label?: string } & Omit<JSX.IntrinsicElements['svg'], 'label'>) {
  return <svg class="fill" viewBox={`0 0 ${w} ${h}`} role="img" aria-label={label} {...rest}>{children}</svg>;
}

/** Whether the screen is so wide that things go side by side; follows when the device is turned. */
export function useWide() {
  const now = () => innerWidth > innerHeight * 1.15, [wide, setWide] = useState(now);
  useEffect(() => { const on = () => setWide(now()); addEventListener('resize', on); return () => removeEventListener('resize', on); }, []);
  return wide;
}

/** Where a pointer is, in the units of the drawing it is on. */
export function pointIn(svg: SVGSVGElement, e: { clientX: number; clientY: number }) {
  const m = svg.getScreenCTM();
  if (!m) return { x: 0, y: 0 };
  const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(m.inverse());
  return { x: p.x, y: p.y };
}

/** Follows one finger from its first touch until it lets go, also outside the element. */
export function track(e: PointerEvent, move: (e: PointerEvent) => void, end: (e: PointerEvent, cancelled: boolean) => void) {
  const id = e.pointerId;
  const on = (ev: PointerEvent) => { if (ev.pointerId === id) move(ev); };
  const off = (ev: PointerEvent) => {
    if (ev.pointerId !== id) return;
    window.removeEventListener('pointermove', on);
    window.removeEventListener('pointerup', off);
    window.removeEventListener('pointercancel', off);
    end(ev, ev.type === 'pointercancel');
  };
  window.addEventListener('pointermove', on);
  window.addEventListener('pointerup', off);
  window.addEventListener('pointercancel', off);
}

/** The drop place under a point: the value of the nearest data-drop attribute. */
export function dropAt(e: { clientX: number; clientY: number }): string | null {
  return document.elementFromPoint(e.clientX, e.clientY)?.closest('[data-drop]')?.getAttribute('data-drop') ?? null;
}

/**
 * Something to drag onto an element with a data-drop attribute. A tap does the obvious thing
 * instead (onTap), so that nobody has to be able to drag.
 */
export function Drag({ onDrop, onTap, disabled, children, kind, label }: { onDrop: (place: string) => void; onTap?: () => void; disabled?: boolean; children: ComponentChildren; kind?: string; label?: string }) {
  const el = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState<{ x: number; y: number } | null>(null);
  const down = (e: PointerEvent) => {
    if (disabled || at) return;
    e.preventDefault();
    const x0 = e.clientX, y0 = e.clientY;
    let far = false;
    setAt({ x: 0, y: 0 });
    // Lights up the places it can go to.
    document.body.classList.add('dragging');
    track(e, (m) => {
      far ||= Math.hypot(m.clientX - x0, m.clientY - y0) > 10;
      setAt({ x: m.clientX - x0, y: m.clientY - y0 });
    }, (u, cancelled) => {
      // The dragged thing itself is under the finger.
      if (el.current) el.current.style.pointerEvents = 'none';
      const place = far && !cancelled ? dropAt(u) : null;
      if (el.current) el.current.style.pointerEvents = '';
      setAt(null);
      document.body.classList.remove('dragging');
      if (cancelled) return;
      if (place !== null) { haptic('LIGHT'); onDrop(place); } else if (!far && onTap) { haptic('LIGHT'); onTap(); }
    });
  };
  return (
    <div ref={el} class={cx('drag', at && 'held', disabled && 'off', kind)} style={at ? { transform: `translate(${at.x}px, ${at.y}px)` } : undefined}
      onPointerDown={down} role="button" tabIndex={disabled ? -1 : 0} aria-label={label} aria-disabled={disabled}
      onKeyDown={(e) => { if (!disabled && onTap && (e.key === 'Enter' || e.key === ' ')) onTap(); }}>
      {children}
    </div>
  );
}

/** Digits, a sign and a decimal point when asked for. */
export function Keypad({ value, onChange, sign, point }: { value: string; onChange: (v: string) => void; sign?: boolean; point?: boolean }) {
  const keys = ['1', '2', '3', '4', '5', '6', '7', '8', '9', sign ? '−' : point ? '.' : '', '0', '⌫'];
  const press = (k: string) => {
    if (k === '⌫') onChange(value.slice(0, -1));
    else if (k === '−') onChange(value.startsWith('−') ? value.slice(1) : '−' + value);
    else if (k === '.' ? !value.includes('.') : value.replace(/\D/g, '').length < 9) onChange(value + k);
  };
  // A keyboard works too: in the web console, or on a tablet that has one.
  const latest = useRef(press);
  latest.current = press;
  useEffect(() => {
    const on = (e: KeyboardEvent) => {
      const k = e.key === 'Backspace' ? '⌫' : e.key === '-' ? '−' : e.key;
      if (k && keys.includes(k)) latest.current(k);
    };
    window.addEventListener('keydown', on);
    return () => window.removeEventListener('keydown', on);
  }, []);
  return (
    <div class="keypad">
      {keys.map((k, i) => k ? <Button key={i} onTap={() => press(k)} label={k === '⌫' ? 'Delete' : undefined}>{k}</Button> : <span key={i} />)}
    </div>
  );
}

/** Minus and plus around a value; with leap also bigger jumps. */
export function Stepper({ value, min, max, step = 1, onChange, text, name, leap, disabled }: { value: number; leap?: number; disabled?: boolean; min: number; max: number; step?: number; onChange: (v: number) => void; text?: string; name: string }) {
  const to = (v: number) => onChange(Math.min(max, Math.max(min, min + Math.round((v - min) / step) * step)));
  return (
    <div class="stepper">
      {leap && <Button kind="soft" onTap={() => to(value - leap)} disabled={disabled || value <= min} label={`${name}: ${leap} less`}>−{leap}</Button>}
      <Button onTap={() => to(value - step)} disabled={disabled || value <= min} label={`${name}: less`}>−</Button>
      <output aria-label={name}>{text ?? value}</output>
      <Button onTap={() => to(value + step)} disabled={disabled || value >= max} label={`${name}: more`}>+</Button>
      {leap && <Button kind="soft" onTap={() => to(value + leap)} disabled={disabled || value >= max} label={`${name}: ${leap} more`}>+{leap}</Button>}
    </div>
  );
}

/** Says a word again, as it is or slowly. */
export function Hear({ word }: { word: string }) {
  return (
    <div class="row">
      <Button kind="soft hear" onTap={() => read([word])}>🔊 Hear the word</Button>
      <Button kind="soft hear" onTap={() => read([word], 0.5)}>🐢 Slowly</Button>
    </div>
  );
}

/** With `use`, "Use Answer" puts the result into the game; `fits` is false for a number that can't be the answer. */
export function Calculator({ grade, onClose, use }: { grade: number; onClose: () => void; use?: { fits: (v: number) => boolean; put: (v: number) => void } }) {
  const [text, setText] = useState('');
  const [done, setDone] = useState(false);
  const equals = () => {
    const v = calculate(text);
    if (v === null) return;
    setText(formatNumber(v));
    setDone(true);
  };
  const press = (k: string) => {
    if (k === 'C') setText('');
    else if (k === '⌫') setText(text.slice(0, -1));
    else if (k === '=') return equals();
    else setText((done && /[\d.(√π]/.test(k) ? '' : text) + k);
    setDone(false);
  };
  const extra = calculatorKeys(grade), result = done ? calculate(text) : null;
  return (
    <div class="overlay" onClick={(e) => { if (e.target === e.currentTarget) onClose(); }}>
      <div class="calc" role="dialog" aria-label="Calculator">
        <output>{use && result !== null && !use.fits(result) && <small>The answer here can't be this number.</small>}{text || '0'}</output>
        <div class="calc-keys">
          <div class="calc-digits">{['7', '8', '9', '4', '5', '6', '1', '2', '3', 'C', '0', '⌫'].map((k) => <Button key={k} onTap={() => press(k)}>{k}</Button>)}</div>
          <div class={cx('calc-ops', extra.length > 4 && 'many')}>{extra.map((k) => <Button key={k} kind="soft" onTap={() => press(k)}>{k === '²' ? 'x²' : k}</Button>)}</div>
        </div>
        <div class="row"><Button kind="soft" onTap={onClose}>Close</Button><Button kind="go" onTap={() => press('=')}>=</Button>{use && <Button kind="go" disabled={result === null || !use.fits(result)} onTap={() => { use.put(result!); onClose(); }}>Use Answer</Button>}</div>
      </div>
    </div>
  );
}

const CHEERS: [string, string][] = [['🌟', 'Great!'], ['🚀', 'Super!'], ['🎉', 'You did it!'], ['🦄', 'Amazing!'], ['🏆', 'Well done!'], ['🐬', 'Brilliant!']];

/** A word of praise, another one each time. */
export function Cheer({ seed }: { seed: string }) {
  const [face, word] = CHEERS[[...seed].reduce((t, c) => t + c.charCodeAt(0), 0) % CHEERS.length];
  return <div class="cheer" role="status"><b>{face}</b>{word}</div>;
}

export function Confetti() {
  return (
    <div class="confetti" aria-hidden="true">
      {Array.from({ length: 36 }, (_, i) => {
        const dir = (i * Math.PI) / 18 + (i % 3) * 0.2, far = 90 + (i % 5) * 32;
        return <i key={i} style={{ background: COLORS[i % 5], '--x': `${Math.cos(dir) * far}px`, '--y': `${Math.sin(dir) * far + 50}px` }} />;
      })}
    </div>
  );
}
