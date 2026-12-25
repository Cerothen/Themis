import type { ComponentChildren } from 'preact';
import { useEffect, useLayoutEffect, useRef, useState } from 'preact/hooks';
import symbols from '../../../../shared/symbols.json';

// --- What the agent sends (core/pages.go) ---------------------------------------------------------

export interface Kid { id: string; name: string; color: string; symbol: string; avatar: string; kind: string }
export interface Named { id: string; label: string; seconds: number }
export interface Feedback { passed: boolean; text: string; earned: number; answer?: string; score?: number; maxScore?: number; stars?: number }
export interface Playing {
  free: boolean; closed: string; earnable: number; cap: number; skipsLeft: number; freeSkip: boolean; id: string; url: string; config: Record<string, unknown>; name: string; marker: string;
  showSkip: boolean; showMute: boolean; showPause: boolean; allowed: string[] | null; trouble: string; failed: string; retries: number; feedback: Feedback | null;
}
export interface Day { remaining: number | null; paused: boolean; reason: string; rule: string; until: string | null; used: number; devices: Named[] | null; apps: Named[] | null; earned: number; bonus: number }
export interface Admin {
  server: string; contact: string | null; deviceId: string; tier: string; paused: string | null; waiting: number; window: string;
  problems: { feature: string; reason?: string }[] | null; filter: string;
}
export interface View {
  version: string; os: string; debug: boolean; lang: string; account: string; brand?: { name: string; logo: string; wordmark: string; color: string; background: string; picture: string } | null; away: boolean; enrolled: boolean; link: string; rules: boolean; cover: string; exempt: boolean; lockout: string;
  children: Kid[] | null; asks: boolean; child: Kid | null; canChangeSignIn: boolean; day: Day | null; ask: { max: number; step: number; pending: number } | null;
  chores: { id: string; name: string; reward: number; status: string }[] | null; games: { key: string; name: string; grades: string[]; own: string; picture: string }[] | null; earn: boolean;
  bank: { seconds: number; usable: boolean; planned: number; added: number; left: number; earnCap: number; earnable: number } | null; open: Named[] | null; play: Playing | null; message: { title: string; body: string } | null;
  blocked: { id: string; label: string; reason: string; rule: string } | null; askApps: boolean; sharing: string;
  privacy: { collects: Record<string, boolean>; retention: Record<string, number> } | null; admin: Admin | null;
}

// --- Talking to the agent -------------------------------------------------------------------------

const hash = () => new URLSearchParams(location.hash.slice(1));
export const wanted = () => hash().get('page') ?? 'home';
/** The key this window was opened with. Without it nothing is answered. */
export const key = hash().get('k') ?? '';

export async function send(name: string, body: Record<string, unknown> = {}): Promise<Record<string, unknown>> {
  try {
    const r = await fetch(`/api/${name}`, { method: 'POST', headers: { 'X-Key': key }, body: JSON.stringify(body) });
    return r.ok ? await r.json() : { error: 'needs_server' };
  } catch {
    return { error: 'needs_server' };
  }
}

/** Shows every change as the agent reports it. */
export async function follow(show: (v: View | null) => void) {
  for (let tag = ''; ;) {
    try {
      const r = await fetch(`/api/state?since=${tag}`, { headers: { 'X-Key': key } });
      if (r.status === 200) {
        const s = await r.json();
        tag = s.tag;
        show(s.view);
      } else if (r.status !== 204) throw new Error(String(r.status));
    } catch {
      show(null);
      tag = '';
      await new Promise((f) => setTimeout(f, 1000));
    }
  }
}

/** Asks the app around the pages, on an iPhone or iPad. */
export const tellApp = (m: 'close' | 'setup') => (window as unknown as { webkit?: { messageHandlers?: { app?: { postMessage(m: string): void } } } }).webkit?.messageHandlers?.app?.postMessage(m);

/** The window belongs to the helper, which closes it. */
export const closeWindow = () => {
  tellApp('close');
   (window as unknown as { chrome?: { webview?: { postMessage(m: string): void } } }).chrome?.webview?.postMessage('close');
};

// --- Texts ----------------------------------------------------------------------------------------

let texts: Record<string, Record<string, string>> = {}, language = 'en', system = '';
export const loadTexts = async () => { texts = await (await fetch('/texts.json')).json(); };
export function speakIn(tag: string, os: string) {
  system = os;
  const short = tag.toLowerCase().split('-')[0];
  language = texts[short] ? tag : 'en';
  document.documentElement.lang = language;
}
export function t(name: string, ...args: (string | number)[]): string {
  const mine = texts[language.toLowerCase().split('-')[0]], s = mine?.[`${name}_${system}`] ?? mine?.[name] ?? texts.en?.[name] ?? (texts.en ? name : '');
  return s.replace(/%(\d)\$[ds]/g, (_, n) => String(args[Number(n) - 1] ?? ''));
}
/** A text whose name comes from the agent, or the words themselves when it isn't one. */
export const say = (name: string) => t(name);

export function span(seconds: number): string {
  const s = Math.max(0, Math.round(seconds)), m = Math.floor(s / 60), h = Math.floor(m / 60);
  if (s < 60) return t('dur_s', s);
  if (h === 0) return t('dur_min', m);
  return m % 60 ? t('dur_h_min', h, m % 60) : t('dur_h', h);
}
export const clock = (at: string) => new Date(at).toLocaleTimeString(language, { hour: 'numeric', minute: '2-digit' });

// --- Pieces ---------------------------------------------------------------------------------------

const emoji = new Map(symbols.symbols.map((s) => [s.id, s.emoji]));
export const picture = (id: string) => emoji.get(id) ?? '🙂';

export function Avatar({ kid, size = 56 }: { kid: Kid; size?: number }) {
  return (
    <span class="avatar" aria-hidden="true" style={{ width: `${size}px`, height: `${size}px`, fontSize: `${size * 0.55}px`, background: kid.color || '#4c6ef5' }}>
      {kid.avatar ? <img src={`/api/avatar/${kid.avatar}?k=${key}`} alt="" /> : kid.symbol ? picture(kid.symbol) : kid.name.slice(0, 1).toUpperCase()}
    </span>
  );
}

export function Card({ title, children, class: c }: { title?: string; children: ComponentChildren; class?: string }) {
  return <section class={`card ${c ?? ''}`}>{title && <h2>{title}</h2>}{children}</section>;
}

/** Stands beside a time that holds banked time. Tabler Icons "pig-money" (MIT). */
export const Piggy = () => (
  <svg class="piggy" viewBox="0 0 24 24" role="img" aria-label={t('dock_bank')}>
    <path d="M15 11v.01M5.173 8.378a3 3 0 1 1 4.656 -1.377M16 4v3.803a6.019 6.019 0 0 1 2.658 3.197h1.341a1 1 0 0 1 1 1v2a1 1 0 0 1 -1 1h-1.342c-.336 .95 -.907 1.8 -1.658 2.473v2.027a1.5 1.5 0 0 1 -3 0v-.583a6.04 6.04 0 0 1 -1 .083h-4a6.04 6.04 0 0 1 -1 -.083v.583a1.5 1.5 0 0 1 -3 0v-2l0 -.027a6 6 0 0 1 4 -10.473h2.5l4.5 -3" />
  </svg>
);

/** How much was earned in this window of the most that can be. */
export const Tank = ({ earnable, cap }: { earnable: number; cap: number }) => (
  <span class="tank" title={t('earn_time')}><i style={{ width: `${Math.round((1 - earnable / cap) * 100)}%` }} /><em>{t('earned_of', span(cap - earnable), span(cap))}</em></span>
);

/** What is in the bank, what was added from it to this window, and how much can still be earned. */
export function BankLines({ bank }: { bank: NonNullable<View['bank']> }) {
  if (!bank.seconds && !bank.added && !bank.earnCap) return null;
  return (
    <div class="bank">
      <p><span>{t('in_bank')}</span><b>{span(bank.seconds)}</b></p>
      {bank.added > 0 && <p><span>{t('bank_added')}</span><b>{bank.left <= 0 ? t('bank_added_used', span(bank.added)) : bank.left < bank.added ? t('bank_added_left', span(bank.added), span(bank.left)) : span(bank.added)}</b></p>}
      {bank.earnCap > 0 && <><p><span>{t('earn_more')}</span><b>{span(bank.earnable)}</b></p><Tank earnable={bank.earnable} cap={bank.earnCap} /></>}
    </div>
  );
}

/** A page over the page. */
export function Sheet({ title, onClose, children }: { title: string; onClose?: () => void; children: ComponentChildren }) {
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => { if (!box.current?.contains(document.activeElement)) box.current?.focus(); }, []);
  const close = useRef(onClose);
  close.current = onClose;
  useLayoutEffect(() => { // wherever the focus is
    const esc = (e: KeyboardEvent) => { if (e.key === 'Escape') close.current?.(); };
    window.addEventListener('keydown', esc);
    return () => window.removeEventListener('keydown', esc);
  }, []);
  return (
    <div class="veil" onClick={(e) => e.target === e.currentTarget && onClose?.()}>
      <div class="sheet" role="dialog" aria-label={title} tabIndex={-1} ref={box}>
        <header><h1>{title}</h1>{onClose && <button class="quiet" onClick={onClose}>{t('close')}</button>}</header>
        {children}
      </div>
    </div>
  );
}

export function Slider({ value, min, max, step, onChange, label }: { value: number; min: number; max: number; step: number; onChange: (n: number) => void; label: string }) {
  return (
    <label class="slider">
      <output>{label}</output>
      <input type="range" value={value} min={min} max={max} step={step} onInput={(e) => onChange(Number(e.currentTarget.value))} />
    </label>
  );
}

/** Sends something and shows what went wrong, or how long to wait after too many tries. */
export function useSend() {
  const [busy, setBusy] = useState(false), [problem, setProblem] = useState('');
  const go = async (name: string, body: Record<string, unknown> = {}) => {
    setBusy(true);
    const r = await send(name, body);
    setBusy(false);
    setProblem(typeof r.wait === 'number' ? t('too_many', r.wait) : r.wrong ? t('wrong_try') : r.error && r.error !== 'away' ? (r.error === 'no' ? t('ask_parent') : r.error === 'setup_failed' ? t('setup_failed', t('server_address')) : say(String(r.error))) : '');
    return !r.wrong && !r.error && !r.wait ? r : null;
  };
  return { go, busy, problem, setProblem };
}
