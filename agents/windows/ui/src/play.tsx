import { useEffect, useRef, useState } from 'preact/hooks';
import { Waiting } from './brand.tsx';
import { say, send, span, t, Tank, type Playing } from './kit.tsx';

interface FromGame { type: string; id?: number; name?: string; args?: Record<string, unknown>; text?: string; rate?: number; passed?: boolean; result?: string; state?: string; message?: string; fatal?: boolean; crash?: boolean }

/** The voice for a language: a natural one if Windows has it, as the plain ones are hard to follow. */
function voice(lang: string): SpeechSynthesisVoice | undefined {
  const short = lang.toLowerCase().split('-')[0];
  const fits = speechSynthesis.getVoices().filter((v) => v.lang.toLowerCase().startsWith(short));
  const rank = (v: SpeechSynthesisVoice) => (/natural/i.test(v.name) ? 4 : 0) + (v.lang.toLowerCase() === lang.toLowerCase() ? 2 : 0) + (v.default ? 1 : 0);
  return fits.sort((a, b) => rank(b) - rank(a))[0];
}

let awake: WakeLockSentinel | undefined;

/** Does what a game asks for and is allowed to; the answer goes back to it. */
async function answer(m: FromGame, allowed: string[], lang: string, muted: boolean, word: (start: number, end: number) => void): Promise<void> {
  const name = m.type === 'speak' ? 'speak' : m.name ?? '';
  const refuse = (code: string, why: string) => Object.assign(new Error(why), { code });
  if (name === 'stopSpeaking') return speechSynthesis.cancel();
  if (!allowed.includes(name)) throw refuse('NOT_ALLOWED', `${name} is not allowed for this game`);
  switch (name) {
    case 'speak': {
      speechSynthesis.cancel();
      if (muted) return;
      const u = new SpeechSynthesisUtterance(m.text ?? '');
      u.lang = lang;
      u.voice = voice(lang) ?? null;
      u.rate = Math.min(2, Math.max(0.4, m.rate ?? 1));
      return new Promise((done, fail) => {
        u.onboundary = (e) => { if (e.name === 'word') word(e.charIndex, e.charIndex + (e.charLength || 1)); };
        u.onend = () => done();
        u.onerror = (e) => (e.error === 'interrupted' || e.error === 'canceled' ? done() : fail(refuse('FAILED', e.error)));
        speechSynthesis.speak(u);
      });
    }
    case 'keepAwake':
      await awake?.release();
      awake = m.args?.on ? await navigator.wakeLock.request('screen') : undefined;
      return;
  }
  throw refuse('NOT_AVAILABLE', `a computer has no ${name}`);
}

/** One round of a game in a frame of its own origin, with what the page lets it do. */
export function Play({ play }: { play: Playing }) {
  const frame = useRef<HTMLIFrameElement>(null), heard = useRef(Date.now());
  const [muted, setMuted] = useState(false), [paused, setPaused] = useState(false);
  const allowed = (play.config?.permissions as string[]) ?? [];
  const post = (m: unknown) => frame.current?.contentWindow?.postMessage(m, new URL(play.url).origin);
  // One after the other: an answer that overtakes "ready" would count as given before the game was there.
  const line = useRef<Promise<unknown>>(Promise.resolve());
  const tell = (body: Record<string, unknown>) => { line.current = line.current.then(() => send('game', body)); };
  const command = (cmd: Record<string, unknown>) => post({ type: 'themis-cmd', cmd });
  const now = useRef({ muted, play });
  now.current = { muted, play };
  useEffect(() => { setPaused(false); heard.current = Date.now(); }, [play.id]);
  useEffect(() => {
    const listen = (e: MessageEvent) => {
      const p = now.current.play;
      if (!p.id || e.source !== frame.current?.contentWindow || e.data?.source !== 'themis-game') return;
      let m: FromGame;
      try { m = JSON.parse(e.data.json); } catch { return; }
      heard.current = Date.now();
      if (m.type === 'speak' || m.type === 'request') {
        const reply = (r: object) => command({ type: 'MDM_REPLY', id: m.id, ...r });
        answer(m, p.config.permissions as string[], String(p.config.locale), now.current.muted, (start, end) => command({ type: 'MDM_WORD', id: m.id, start, end })).then(() => reply({ ok: true, value: null }), (x) => reply({ ok: false, code: x.code ?? 'FAILED', message: x.message }));
      } else if (['ready', 'save', 'error', 'submit', 'skip'].includes(m.type)) {
        tell({ id: p.id, game: { type: m.type, passed: !!m.passed, result: m.result ?? '', state: m.state ?? '', message: m.message ?? '', fatal: !!m.fatal, crash: !!m.crash } });
        if (m.type === 'ready' && now.current.muted) command({ type: 'MDM_MUTE', muted: true });
      }
    };
    window.addEventListener('message', listen);
    // A game stuck in a loop doesn't answer; the way out must still work.
    const beat = setInterval(() => {
      if (!now.current.play.id || now.current.play.feedback) { heard.current = Date.now(); return; }
      post({ type: 'themis-ping' });
      if (Date.now() - heard.current > 20_000) {
        heard.current = Infinity;
        tell({ id: now.current.play.id, game: { type: 'error', message: 'Not responding', fatal: true } });
      }
    }, 2000);
    return () => {
      window.removeEventListener('message', listen);
      clearInterval(beat);
      speechSynthesis.cancel();
      void awake?.release();
    };
  }, []);
  const go = (what: string) => void send(what, { id: play.id });
  const f = play.feedback, canSkip = play.freeSkip || play.skipsLeft > 0;
  const skip = <button disabled={!canSkip} onClick={() => go('skip')}>{play.free ? t('other_question') : play.freeSkip ? t('skip') : canSkip ? t('skip_left', play.skipsLeft) : t('no_skips')}</button>;
  return (
    <div class="play">
      <header>
        <button class="quiet" onClick={() => go('quit')}>{t('back')}</button>
        <b>{play.name}</b>
        {!play.free && play.cap > 0 && <Tank earnable={play.earnable} cap={play.cap} />}
        <span class="space" />
        {play.id && !f && !play.failed && (
          <>
            {play.showPause && <button onClick={() => { command({ type: paused ? 'MDM_RESUME' : 'MDM_PAUSE' }); setPaused(!paused); }}>{paused ? t('resume') : t('pause')}</button>}
            {play.showMute && <button onClick={() => { if (!muted) speechSynthesis.cancel(); command({ type: 'MDM_MUTE', muted: !muted }); setMuted(!muted); }}>{muted ? t('sound_on') : t('mute')}</button>}
            {(play.showSkip || play.freeSkip) && skip}
          </>
        )}
      </header>
      {play.trouble && !play.failed && !f && <p class="note">{t('trouble_free_skip')}</p>}
      {play.id ? (
        <iframe key={play.id} ref={frame} src={play.url} title={play.name} sandbox="allow-scripts allow-same-origin" allow={[['camera', 'camera'], ['microphone', 'microphone'], ['location', 'geolocation']].filter(([p]) => allowed.includes(p)).map(([, a]) => `${a} ${new URL(play.url).origin}`).concat(`autoplay ${new URL(play.url).origin}`).join('; ')}
          onLoad={() => { post({ type: 'themis-init', config: play.config }); frame.current?.focus(); }} />
      ) : (
        <div class="center grow">{play.closed && play.closed !== 'games_loading' ? <p class="big">{say(play.closed)}</p> : <Waiting>{say(play.closed || 'one_moment')}</Waiting>}<button class="main" onClick={() => go(play.closed === 'games_loading' ? 'next' : 'quit')}>{play.closed === 'games_loading' ? t('try_again') : t('close')}</button></div>
      )}
      {play.failed && !f && <div class="result"><b>{t('game_problem')}</b><button onClick={() => go('retry')}>{t('try_again')}</button>{skip}</div>}
      {f && (
        <div class={`result ${f.passed ? 'good' : ''}`} role="status">
          <span>
            <b>{f.text === 'wrong_answer' ? t('wrong_answer', f.answer ?? '') : say(f.text)}</b>
            {f.earned > 0 && <b class="plus"> +{span(f.earned)}</b>}
            {!!f.stars && <span> {'⭐'.repeat(f.stars)}</span>}
            {f.score != null && <span> {t('score', f.maxScore != null ? `${f.score}/${f.maxScore}` : f.score)}</span>}
          </span>
          {!f.passed && f.text !== 'earn_revoked' && <button onClick={() => go('retry')}>{play.free ? t('try_again') : play.retries === 0 ? t('try_again_half') : t('try_again_none')}</button>}
          <button class="main" autoFocus onClick={() => go(f.text === 'earn_revoked' ? 'quit' : 'next')}>{f.text === 'earn_revoked' ? t('close') : f.passed ? t('next_question') : t('other_question')}</button>
        </div>
      )}
      {play.marker && <small class="marker">{play.marker}</small>}
    </div>
  );
}
