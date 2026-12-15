import { Alert, Badge, Button, Code, Group, Loader, Stack, Switch, Text } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { api, unwrap } from '../api/client';

/** The config passed to window.MDM.init: spec 2.0 fields plus the 1.x ones, as the tablet sends it. */
export type ReplayConfig = {
  seed: string;
  grade: string;
  settings: Record<string, unknown>;
  replayMode: boolean;
  replayState: unknown;
  locale?: string;
  savedState?: Record<string, unknown>;
  accessibilityPrefs?: { reducedMotion: boolean; colorblindMode: boolean; highContrast: boolean };
};

/** Builds the full init config, filling in what the console has no value for. */
export function initConfig(c: ReplayConfig, width: number, height: number) {
  return {
    levelIndex: 0,
    contentPayload: [],
    savedState: {},
    locale: navigator.language || 'en',
    accessibilityPrefs: { reducedMotion: false, colorblindMode: false, highContrast: false },
    safeAreaInsets: { top: 0, bottom: 0, left: 0, right: 0 },
    viewport: { width, height },
    ...c,
  };
}

type GameEvent = { type: string; passed?: boolean; result?: string; text?: string; message?: string; fatal?: boolean; data?: string; state?: string };

// Messages a game may post to the console itself (spec 2.0), mapped to the host script's events.
const direct: Record<string, (m: Record<string, unknown>) => GameEvent> = {
  MDM_READY: () => ({ type: 'ready' }),
  MDM_PROGRESS: (m) => ({ type: 'progress', data: JSON.stringify(m.payload ?? m.data ?? null) }),
  MDM_SUBMIT_ANSWER: (m) => {
    const p = m.payload ?? m.result ?? m.resultJson;
    const passed = m.passed ?? (p && typeof p === 'object' ? (p as { passed?: boolean }).passed : false);
    return { type: 'submit', passed: !!passed, result: typeof p === 'string' ? p : JSON.stringify(p ?? null) };
  },
  MDM_SAVE_STATE: (m) => ({ type: 'save', state: JSON.stringify(m.payload ?? m.state ?? null) }),
  MDM_SPEAK: (m) => ({ type: 'speak', text: String(m.text ?? (m.payload as { text?: string })?.text ?? '') }),
  MDM_ERROR: (m) => {
    const e = (m.payload ?? m.error ?? m) as { message?: string; fatal?: boolean };
    return { type: 'error', message: String(e.message ?? 'error'), fatal: !!e.fatal };
  },
  MDM_REQUEST_SKIP: () => ({ type: 'skip' }),
  MDM_HAPTIC: () => ({ type: 'haptic' }),
};

/**
 * Plays an archived custom game version in an iframe with sandbox="allow-scripts" only: an opaque
 * origin with no cookies, storage or access to this page. Files come from a short-lived signed
 * path whose CSP names only that path. The injected host script (shared/games/host.js) talks to
 * us with postMessage; spec 2.0 games may also post MDM_* messages themselves.
 */
export function SandboxedReplayViewer({
  gameId,
  version,
  config,
  height = 520,
  notExact,
}: {
  gameId: string;
  version: string;
  config: ReplayConfig;
  height?: number;
  /** Shown when the package's seed doesn't fix the whole round (seedMode NONE or INITIAL_LAYOUT). */
  notExact?: boolean;
}) {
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
      if (e.source !== frame.current?.contentWindow) return;
      const d = e.data as { source?: string; json?: string; type?: string } | null;
      let ev: GameEvent | null = null;
      if (d?.source === 'themis-game' && typeof d.json === 'string') {
        try {
          ev = JSON.parse(d.json) as GameEvent;
        } catch {
          return;
        }
      } else if (d && typeof d.type === 'string' && direct[d.type]) {
        ev = direct[d.type](d as Record<string, unknown>);
      }
      if (!ev || ev.type === 'loaded' || ev.type === 'haptic') return;
      if (ev.type === 'speak' && ev.text && !muted) {
        try {
          speechSynthesis.cancel();
          speechSynthesis.speak(new SpeechSynthesisUtterance(ev.text));
        } catch {
          /* no speech here */
        }
      }
      const got = ev;
      setEvents((list) => [...list.slice(-29), got]);
    };
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, [muted]);

  const cmd = (c: Record<string, unknown>) => frame.current?.contentWindow?.postMessage({ type: 'themis-cmd', cmd: c }, '*');
  const start = () => {
    setEvents([]);
    setPaused(false);
    const w = frame.current?.clientWidth ?? 800;
    frame.current?.contentWindow?.postMessage({ type: 'themis-init', config: initConfig(config, w, height) }, '*');
  };
  useEffect(() => () => cmd({ type: 'MDM_DESTROY' }), []);

  if (link.error) return <Alert color="red">{(link.error as Error).message}</Alert>;
  if (!link.data) return <Loader size="sm" />;
  const submit = [...events].reverse().find((e) => e.type === 'submit');
  const progress = [...events].reverse().find((e) => e.type === 'progress');
  const saved = [...events].reverse().find((e) => e.type === 'save');
  let result: Record<string, unknown> | null = null;
  try {
    const r = submit?.result ? JSON.parse(submit.result) : null;
    result = r && typeof r === 'object' ? r : null;
  } catch {
    result = null;
  }
  return (
    <Stack gap="xs">
      {notExact && config.replayMode && (
        <Alert color="yellow" variant="light">
          This game's seed only sets up the start (or nothing at all), so the replay may not match what the child saw exactly.
        </Alert>
      )}
      <iframe
        ref={frame}
        key={JSON.stringify(config)}
        title={`${gameId} ${version}`}
        src={link.data.url}
        sandbox="allow-scripts"
        referrerPolicy="no-referrer"
        allow=""
        onLoad={start}
        style={{ width: '100%', height, border: '1px solid var(--mantine-color-default-border)', borderRadius: 8, background: '#fff' }}
      />
      <Group gap="xs">
        {events.some((e) => e.type === 'ready') ? <Badge color="green">Ready</Badge> : <Badge color="gray">Loading</Badge>}
        <Button
          size="compact-xs"
          variant="default"
          onClick={() => {
            cmd({ type: paused ? 'MDM_RESUME' : 'MDM_PAUSE' });
            setPaused(!paused);
          }}
        >
          {paused ? 'Resume' : 'Pause'}
        </Button>
        <Switch
          size="xs"
          label="Mute"
          checked={muted}
          onChange={(e) => {
            setMuted(e.currentTarget.checked);
            cmd({ type: 'MDM_MUTE', muted: e.currentTarget.checked });
          }}
        />
        {progress?.data && <Badge variant="light">Progress {progress.data.slice(0, 60)}</Badge>}
        {submit && <Badge color={submit.passed ? 'green' : 'red'}>{submit.passed ? 'Submitted: passed' : 'Submitted: not passed'}</Badge>}
        {result && typeof result.score === 'number' && (
          <Badge variant="light">
            Score {String(result.score)}
            {typeof result.maxScore === 'number' ? ` / ${String(result.maxScore)}` : ''}
          </Badge>
        )}
        {result && typeof result.stars === 'number' && <Badge variant="light">{'★'.repeat(Math.max(0, Math.min(5, result.stars)))}</Badge>}
        {events.some((e) => e.type === 'skip') && <Badge variant="light">Asked to skip</Badge>}
        {events
          .filter((e) => e.type === 'error')
          .slice(-1)
          .map((e, i) => (
            <Badge key={i} color="red" variant="light">
              {e.fatal ? 'Fatal: ' : ''}
              {e.message}
            </Badge>
          ))}
      </Group>
      {submit?.result && (
        <Text size="xs">
          Result from this run: <Code>{submit.result.slice(0, 300)}</Code>
        </Text>
      )}
      {saved?.state && (
        <Text size="xs">
          Saved state (not kept in the console): <Code>{saved.state.slice(0, 200)}</Code>
        </Text>
      )}
    </Stack>
  );
}
