import { Alert, Badge, Code, Group, Loader, Stack, Text } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { api, unwrap } from '../api/client';

export type ReplayConfig = {
  seed: string;
  grade: string;
  settings: Record<string, unknown>;
  replayMode: boolean;
  replayState: unknown;
};

type GameEvent = { type: string; passed?: boolean; replayStateJson?: string; text?: string; message?: string };

/**
 * Plays an archived custom game version in an iframe with sandbox="allow-scripts" only: an opaque
 * origin with no cookies, storage or access to this page. Files come from a short-lived signed
 * path whose CSP names only that path. The game talks to us with postMessage.
 */
export function SandboxedReplayViewer({
  gameId,
  version,
  config,
  height = 520,
}: {
  gameId: string;
  version: string;
  config: ReplayConfig;
  height?: number;
}) {
  const frame = useRef<HTMLIFrameElement>(null);
  const [events, setEvents] = useState<GameEvent[]>([]);
  const link = useQuery({
    queryKey: ['replay-url', gameId, version],
    queryFn: () => unwrap(api.POST('/api/v1/custom-games/{id}/versions/{version}/replay-url', { params: { path: { id: gameId, version } } })),
    staleTime: 30 * 60_000,
  });

  useEffect(() => {
    const onMessage = (e: MessageEvent) => {
      if (e.source !== frame.current?.contentWindow) return;
      const d = e.data as GameEvent & { source?: string };
      if (d?.source !== 'themis-game' || d.type === 'loaded') return;
      setEvents((list) => [...list.slice(-19), d]);
    };
    window.addEventListener('message', onMessage);
    return () => window.removeEventListener('message', onMessage);
  }, []);

  const start = () => {
    setEvents([]);
    frame.current?.contentWindow?.postMessage({ type: 'themis-init', config }, '*');
  };

  if (link.error) return <Alert color="red">{(link.error as Error).message}</Alert>;
  if (!link.data) return <Loader size="sm" />;
  const submit = [...events].reverse().find((e) => e.type === 'submit');
  return (
    <Stack gap="xs">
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
        {submit && <Badge color={submit.passed ? 'green' : 'red'}>{submit.passed ? 'Submitted: passed' : 'Submitted: not passed'}</Badge>}
        {events
          .filter((e) => e.type === 'error')
          .slice(-1)
          .map((e, i) => (
            <Badge key={i} color="red" variant="light">
              {e.message}
            </Badge>
          ))}
      </Group>
      {submit?.replayStateJson && (
        <Text size="xs">
          Replay state from this run: <Code>{submit.replayStateJson.slice(0, 300)}</Code>
        </Text>
      )}
    </Stack>
  );
}
