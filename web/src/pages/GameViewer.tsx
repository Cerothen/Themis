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

interface GameEvent { type: string; passed?: boolean; result?: string; text?: string; message?: string; fatal?: boolean }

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

/**
 * Plays a stored game version in an iframe with sandbox="allow-scripts" only: an opaque origin with
 * no cookies, storage or access to this page. Files come from a short-lived signed path.
 */
export function GameViewer({ gameId, version, config, inexact }: { gameId: string; version: string; config: GameConfig; inexact?: boolean }) {
  const { t, i18n } = useTranslation();
  const frame = useRef<HTMLIFrameElement>(null);
  const [events, setEvents] = useState<GameEvent[]>([]);
  const [paused, setPaused] = useState(false);
  const [muted, setMuted] = useState(false);
  const link = useQuery({
    queryKey: ['replay-url', gameId, version],
    queryFn: () => unwrap(api.POST('/api/v1/custom-games/{id}/versions/{version}/replay-url', { params: { path: { id: gameId, version } } })),
    staleTime: 30 * 60_000,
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
      if (ev.type === 'speak' && ev.text && !muted && 'speechSynthesis' in window) {
        speechSynthesis.cancel();
        speechSynthesis.speak(new SpeechSynthesisUtterance(ev.text));
      }
      const got = ev;
      setEvents((list) => [...list.slice(-29), got]);
    };
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, [muted]);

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
      {inexact && config.replayMode && <Alert color="yellow" variant="light">{t('cg.inexact')}</Alert>}
      <iframe
        ref={frame}
        key={JSON.stringify(config)}
        title={`${gameId} ${version}`}
        src={link.data.url}
        sandbox="allow-scripts"
        referrerPolicy="no-referrer"
        allow=""
        onLoad={start}
        style={{ width: '100%', height: HEIGHT, border: '1px solid var(--mantine-color-default-border)', borderRadius: 8, background: '#fff' }}
      />
      <Group gap="xs">
        <Badge color={last('ready') ? 'green' : 'gray'}>{t(last('ready') ? 'cg.ready' : 'cg.loading')}</Badge>
        <Button size="compact-xs" variant="default" onClick={() => { command({ type: paused ? 'MDM_RESUME' : 'MDM_PAUSE' }); setPaused(!paused); }}>{t(paused ? 'cg.resume' : 'cg.pause')}</Button>
        <Switch size="xs" label={t('cg.mute')} checked={muted} onChange={(e) => { setMuted(e.currentTarget.checked); command({ type: 'MDM_MUTE', muted: e.currentTarget.checked }); }} />
        {submit && <Badge color={submit.passed ? 'green' : 'red'}>{t(submit.passed ? 'cg.passed' : 'cg.notPassed')}</Badge>}
      </Group>
      {error && <Text size="xs" c="red">{error.message}</Text>}
    </Stack>
  );
}
