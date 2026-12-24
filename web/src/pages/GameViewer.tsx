import { Alert, Badge, Button, Group, Loader, Stack, Switch, Text } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { errorText } from '../api/errors';

/** What window.MDM.init gets, as the device sends it (docs/spec/custom-games.md). */
export interface GameConfig {
  seed: string;
  grade: string;
  settings: Record<string, unknown>;
  replayMode: boolean;
  replayState: unknown;
  locale?: string;
}

interface GameEvent { type: string; id?: number; name?: string; args?: Record<string, unknown>; passed?: boolean; result?: string; text?: string; rate?: number; message?: string; fatal?: boolean }

const HEIGHT = 520;

/** Messages a spec 2.0 game may post itself, turned into the host script's events. */
function direct(m: Record<string, unknown>): GameEvent | null {
  const p = m.payload as Record<string, unknown> | string | undefined;
  const inner = typeof p === 'object' ? p : undefined;
  switch (m.type) {
    case 'MDM_READY': return { type: 'ready' };
    case 'MDM_SUBMIT_ANSWER': return { type: 'submit', passed: !!(m.passed ?? inner?.passed), result: typeof p === 'string' ? p : JSON.stringify(p ?? null) };
    case 'MDM_SPEAK': return { type: 'speak', text: String(m.text ?? inner?.text ?? '') };
    case 'MDM_ERROR': return { type: 'error', message: String(inner?.message ?? m.message ?? ''), fatal: !!inner?.fatal };
    default: return null;
  }
}

/** What this page can do for a game; camera, microphone and location are the browser's own. */
const SUPPORTED = ['speak', 'vibrate', 'keepAwake', 'camera', 'microphone', 'location', 'internet'];

/** Kept while it speaks: Chrome drops an utterance nobody holds, and its events with it. */
const held = new Set<SpeechSynthesisUtterance>();

/** The browser's voices, which some browsers load only when first asked. */
const voices = () => new Promise<SpeechSynthesisVoice[]>((done) => {
  const have = speechSynthesis.getVoices();
  if (have.length) return done(have);
  const finish = () => { clearTimeout(late); speechSynthesis.removeEventListener('voiceschanged', finish); done(speechSynthesis.getVoices()); };
  const late = setTimeout(finish, 1500);
  speechSynthesis.addEventListener('voiceschanged', finish);
});

/** Reads a text aloud in the game's language, whatever language this page has. */
async function speak(text: string, rate: number, lang: string, word: (start: number, end: number) => void): Promise<void> {
  const short = lang.toLowerCase().split('-')[0];
  const fits = (await voices()).filter((v) => v.lang.toLowerCase().replace('_', '-').split('-')[0] === short);
  if (!fits.length) throw Object.assign(new Error(`no ${short} voice`), { code: 'NOT_AVAILABLE' });
  if (speechSynthesis.speaking || speechSynthesis.pending) {
    speechSynthesis.cancel();
    // Chrome loses what is said in the same moment as cancel().
    await new Promise((r) => setTimeout(r, 80));
  }
  speechSynthesis.resume();
  await new Promise<void>((done, fail) => {
    const u = new SpeechSynthesisUtterance(text);
    u.voice = fits.find((v) => v.default) ?? fits.find((v) => v.localService) ?? fits[0];
    u.lang = u.voice.lang;
    u.rate = Math.min(2, Math.max(0.4, rate));
    u.onboundary = (e) => { if (e.name === 'word') word(e.charIndex, e.charIndex + (e.charLength || 1)); };
    u.onend = () => done();
    u.onerror = (e) => (e.error === 'interrupted' || e.error === 'canceled' ? done() : fail(Object.assign(new Error(e.error), { code: 'FAILED' })));
    held.clear();
    held.add(u);
    speechSynthesis.speak(u);
  });
}

/** Answers a game's call that waits for one. The rest need a device. */
async function answer(ev: GameEvent, allowed: string[], muted: boolean, lang: string, word: (start: number, end: number) => void): Promise<void> {
  const name = ev.type === 'speak' ? 'speak' : ev.name ?? '';
  if (name === 'stopSpeaking') return window.speechSynthesis?.cancel();
  if (!allowed.includes(name)) throw Object.assign(new Error(`${name} is not allowed for this game`), { code: 'NOT_ALLOWED' });
  if (name === 'speak' && 'speechSynthesis' in window) return muted ? undefined : speak(ev.text ?? '', ev.rate ?? 1, lang, word);
  if (name === 'keepAwake') return;
  throw Object.assign(new Error(`${name} needs a device`), { code: 'NOT_AVAILABLE' });
}

/**
 * Plays a stored game version in an iframe with sandbox="allow-scripts" only: an opaque origin with
 * no cookies, storage or access to this page. Files come from a short-lived signed path.
 */
export function GameViewer({ gameId, version, config, permissions, lang = 'en' }: { gameId: string; version: string; config: GameConfig; permissions: string[]; /** What the game's texts are in. */ lang?: string }) {
  const { t, i18n } = useTranslation();
  const frame = useRef<HTMLIFrameElement>(null);
  const [events, setEvents] = useState<GameEvent[]>([]);
  const [paused, setPaused] = useState(false);
  const [muted, setMuted] = useState(false);
  const [silent, setSilent] = useState(false);
  const link = useQuery({
    queryKey: ['replay-url', gameId, version],
    queryFn: () => unwrap(api.POST('/api/v1/custom-games/{id}/versions/{version}/replay-url', { params: { path: { id: gameId, version } } })),
    // A new link would load the page again in the middle of a round, whatever changed elsewhere.
    staleTime: 'static',
    gcTime: 0,
  });
  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      if (e.source !== frame.current?.contentWindow || !e.data || typeof e.data !== 'object') return;
      const d = e.data as Record<string, unknown>;
      let ev: GameEvent | null;
      try {
        ev = d.source === 'themis-game' && typeof d.json === 'string' ? (JSON.parse(d.json) as GameEvent) : direct(d);
      } catch {
        return;
      }
      if (!ev) return;
      if (ev.type === 'speak' || ev.type === 'request') {
        const id = ev.id;
        const reply = (r: object) => frame.current?.contentWindow?.postMessage({ type: 'themis-cmd', cmd: { type: 'MDM_REPLY', id, ...r } }, '*');
        const word = (start: number, end: number) => frame.current?.contentWindow?.postMessage({ type: 'themis-cmd', cmd: { type: 'MDM_WORD', id, start, end } }, '*');
        void answer(ev, permissions, muted, lang, word).then(() => reply({ ok: true, value: null }), (x: Error & { code?: string }) => {
          if (ev?.type === 'speak' && x.code !== 'NOT_ALLOWED') setSilent(true);
          reply({ ok: false, code: x.code ?? 'FAILED', message: x.message });
        });
        return;
      }
      const got = ev;
      setEvents((list) => [...list.slice(-29), got]);
    };
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, [muted, permissions, lang]);
  // Nothing goes on talking after the game is closed.
  useEffect(() => () => window.speechSynthesis?.cancel(), []);

  const post = (m: unknown) => frame.current?.contentWindow?.postMessage(m, '*');
  const command = (cmd: Record<string, unknown>) => post({ type: 'themis-cmd', cmd });
  const start = () => {
    setEvents([]);
    setPaused(false);
    post({
      type: 'themis-init',
      config: {
        levelIndex: 0, contentPayload: [], savedState: {}, locale: i18n.language,
        accessibilityPrefs: { reducedMotion: false, colorblindMode: false, highContrast: false },
        safeAreaInsets: { top: 0, bottom: 0, left: 0, right: 0 },
        viewport: { width: frame.current?.clientWidth ?? 800, height: HEIGHT },
        permissions: permissions.filter((p) => SUPPORTED.includes(p)),
        ...config,
      },
    });
  };
  if (link.error) return <Alert color="red">{errorText(link.error)}</Alert>;
  if (!link.data) return <Loader size="sm" />;
  const last = (type: string) => events.filter((e) => e.type === type).at(-1);
  const submit = last('submit');
  const error = last('error');
  return (
    <Stack gap="xs">
      <iframe
        ref={frame}
        key={JSON.stringify(config)}
        title={`${gameId} ${version}`}
        src={link.data.url}
        sandbox="allow-scripts"
        referrerPolicy="no-referrer"
        allow={['camera', 'microphone', 'location'].filter((p) => permissions.includes(p)).map((p) => `${p === 'location' ? 'geolocation' : p} *`).join('; ')}
        onLoad={start}
        style={{ width: '100%', height: HEIGHT, border: '1px solid var(--mantine-color-default-border)', borderRadius: 8, background: '#031c1a', colorScheme: 'normal' }}
      />
      <Group gap="xs">
        <Badge color={last('ready') ? 'green' : 'gray'}>{t(last('ready') ? 'cg.ready' : 'cg.loading')}</Badge>
        <Button size="compact-xs" variant="default" onClick={() => { command({ type: paused ? 'MDM_RESUME' : 'MDM_PAUSE' }); setPaused(!paused); }}>{t(paused ? 'cg.resume' : 'cg.pause')}</Button>
        <Switch size="xs" label={t('cg.mute')} checked={muted} onChange={(e) => { setMuted(e.currentTarget.checked); command({ type: 'MDM_MUTE', muted: e.currentTarget.checked }); }} />
        {submit && <Badge color={submit.passed ? 'green' : 'red'}>{t(submit.passed ? 'cg.passed' : 'cg.notPassed')}</Badge>}
      </Group>
      {silent && <Text size="xs" c="dimmed">{t('cg.noVoice')}</Text>}
      {error && <Text size="xs" c="red">{error.message}</Text>}
    </Stack>
  );
}
