import { useEffect, useRef, useState } from 'preact/hooks';
import { Wheel } from './brand.tsx';
import { Avatar, picture, t, useSend, type Kid } from './kit.tsx';
import symbols from '../../../../shared/symbols.json';

const DOTS = ['1', '2', '3', '4', '5', '6', '7', '8', '9'];
const at = (d: string) => ({ x: 50 + ((Number(d) - 1) % 3) * 100, y: 50 + Math.floor((Number(d) - 1) / 3) * 100 });

/** Three by three dots to draw through; the arrow keys and Tab with Space work as well. */
export function Pattern({ onDone }: { onDone: (dots: string) => void }) {
  const [path, setPath] = useState<string[]>([]), [end, setEnd] = useState<{ x: number; y: number } | null>(null);
  const place = (e: PointerEvent) => {
    const r = (e.currentTarget as Element).getBoundingClientRect();
    return { x: ((e.clientX - r.left) / r.width) * 300, y: ((e.clientY - r.top) / r.height) * 300 };
  };
  const touch = (p: { x: number; y: number }) => {
    const d = DOTS.find((x) => Math.hypot(at(x).x - p.x, at(x).y - p.y) < 34);
    if (d) setPath((old) => (old.includes(d) ? old : [...old, d]));
  };
  const finish = () => { setEnd(null); if (path.length >= 4) onDone(path.join('-')); setPath([]); };
  return (
    <div>
      <svg class="pattern" viewBox="0 0 300 300" onPointerDown={(e) => { e.currentTarget.setPointerCapture(e.pointerId); setPath([]); setEnd(place(e)); touch(place(e)); }}
        onPointerMove={(e) => { if (end) { setEnd(place(e)); touch(place(e)); } }} onPointerUp={finish}>
        <polyline points={[...path.map((d) => `${at(d).x},${at(d).y}`), ...(end && path.length ? [`${end.x},${end.y}`] : [])].join(' ')} />
        {DOTS.map((d) => (
          <circle key={d} cx={at(d).x} cy={at(d).y} r={path.includes(d) ? 20 : 13} class={path.includes(d) ? 'on' : ''} tabIndex={0} role="button" aria-label={d}
            onKeyDown={(e) => { if (e.key === ' ') { e.preventDefault(); touch(at(d)); } if (e.key === 'Enter') finish(); }} />
        ))}
      </svg>
      <p class="hint">{t('pattern_hint')}</p>
    </div>
  );
}

/** Asks for one secret of a kind. */
export function Secret({ busy, ...p }: { kind: string; choices?: string[]; onDone: (s: string) => void; busy?: boolean }) {
  const box = useRef<HTMLDivElement>(null);
  // Nothing can be typed or drawn while it is checked; then the field is ready again.
  useEffect(() => { if (!busy) box.current?.querySelector('input')?.focus(); }, [busy]);
  return (
    <div class="checking" aria-busy={busy}>
      <div ref={box} inert={busy}><Fields {...p} busy={busy} /></div>
      {busy && <Wheel label={t('checking')} />}
    </div>
  );
}

function Fields({ kind, choices, onDone, busy }: { kind: string; choices?: string[]; onDone: (s: string) => void; busy?: boolean }) {
  const [text, setText] = useState('');
  if (kind === 'pattern') return <Pattern onDone={onDone} />;
  if (kind === 'symbol') {
    return (
      <div class="symbols">
        {(choices ?? symbols.symbols.map((s) => s.id)).map((id) => <button key={id} disabled={busy} aria-label={id} onClick={() => onDone(id)}>{picture(id)}</button>)}
      </div>
    );
  }
  const pin = kind === 'pin';
  return (
    <form class="secret" onSubmit={(e) => { e.preventDefault(); onDone(text); setText(''); }}>
      <input type="password" autocomplete="off" autoFocus aria-label={pin ? t('pin') : t('password')} placeholder={pin ? t('pin') : t('password')} inputMode={pin ? 'numeric' : 'text'} value={text}
        onInput={(e) => setText(pin ? e.currentTarget.value.replace(/\D/g, '') : e.currentTarget.value)} />
      {pin && <div class="keys">{[...'123456789', '⌫', '0'].map((k) => <button type="button" key={k} onClick={() => setText((s) => (k === '⌫' ? s.slice(0, -1) : s + k))}>{k}</button>)}<button class="main" disabled={busy || !text}>{t('ok')}</button></div>}
      {!pin && <button class="main" disabled={busy || !text}>{t('ok')}</button>}
    </form>
  );
}

/** Who is there? Then their own way to show it. */
export function Who({ kids, onDone }: { kids: Kid[]; onDone?: () => void }) {
  const [kid, setKid] = useState<Kid | null>(null), [choices, setChoices] = useState<string[]>();
  const { go, busy, problem, setProblem } = useSend();
  useEffect(() => {
    setChoices(undefined);
    setProblem('');
    if (kid?.kind === 'symbol') void go('choices', { child: kid.id }).then((r) => r && setChoices(r.choices as string[]));
  }, [kid?.id]);
  const enter = async (k: Kid, secret = '') => {
    if (await go('signin', { child: k.id, secret })) return onDone?.();
    if (k.kind === 'symbol') { // new pictures, so trying them all doesn't work
      const r = await go('choices', { child: k.id });
      setChoices(r?.choices as string[]);
      setProblem(t('wrong_try'));
    }
  };
  if (!kids.length) return <p>{t('no_child_here')}</p>;
  if (!kid) {
    return (
      <div class="kids">
        {kids.map((k) => <button key={k.id} onClick={() => (k.kind === 'none' ? void enter(k) : setKid(k))}><Avatar kid={k} size={96} /><b>{k.name}</b></button>)}
        {problem && <p class="problem">{problem}</p>}
      </div>
    );
  }
  return (
    <div class="center">
      <Avatar kid={kid} size={72} />
      <h2>{t('hi', kid.name)}</h2>
      {kid.kind === 'symbol' && <p>{t('pick_picture')}</p>}
      {(kid.kind !== 'symbol' || choices) && <Secret kind={kid.kind} choices={choices} busy={busy} onDone={(s) => void enter(kid, s)} />}
      <p class="problem" role="alert">{problem}</p>
      <button class="quiet" onClick={() => setKid(null)}>{t('not_me')}</button>
    </div>
  );
}

const KINDS = ['none', 'symbol', 'pattern', 'pin', 'password'];

/** The child's own sign-in: the old one first, then the new one twice. */
export function MySignIn({ kid, onDone }: { kid: Kid; onDone: () => void }) {
  const [old, setOld] = useState<string | null>(kid.kind === 'none' ? '' : null), [kind, setKind] = useState(''), [first, setFirst] = useState(''), [choices, setChoices] = useState<string[]>();
  const { go, busy, problem, setProblem } = useSend();
  useEffect(() => { if (kid.kind === 'symbol') void go('choices', { child: kid.id }).then((r) => r && setChoices(r.choices as string[])); }, []);
  const save = async (k: string, secret: string) => { if (await go('change', { kind: k, new: secret, secret: old })) onDone(); };
  if (old === null) {
    return <div class="center"><p>{t('sign_in_now')}</p>{(kid.kind !== 'symbol' || choices) && <Secret kind={kid.kind} choices={choices} busy={busy} onDone={async (s) => { if (await go('change', { secret: s })) setOld(s); }} />}<p class="problem" role="alert">{problem}</p></div>;
  }
  if (!kind) {
    const names: Record<string, string> = { none: t('kind_none'), symbol: t('kind_symbol'), pattern: t('kind_pattern'), pin: t('pin'), password: t('password') };
    return <div class="center"><p>{t('choose_sign_in')}</p>{KINDS.map((k) => <button key={k} disabled={busy} onClick={() => (k === 'none' ? void save(k, '') : setKind(k))}>{names[k]}</button>)}<p class="problem" role="alert">{problem}</p></div>;
  }
  return (
    <div class="center">
      <p>{first ? t('new_sign_in_again') : t('new_sign_in')}</p>
      <Secret key={first} kind={kind} busy={busy} onDone={(s) => {
        if (!first) {
          if ((kind === 'pin' || kind === 'password') && s.length < 4) return setProblem(t('secret_short'));
          setProblem('');
          return setFirst(s);
        }
        if (s !== first) { setFirst(''); return setProblem(t('not_the_same')); }
        void save(kind, s);
      }} />
      <p class="problem" role="alert">{problem}</p>
      <button class="quiet" onClick={() => { setKind(''); setFirst(''); }}>{t('back')}</button>
    </div>
  );
}
