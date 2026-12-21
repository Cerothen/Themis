import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import { useMe } from '../api/hooks';

/** Live events from /api/v1/ws: refetch what is on screen shortly after anything changes. */
export function useLiveEvents() {
  const qc = useQueryClient();
  const signedIn = !!useMe().data;
  useEffect(() => {
    if (!signedIn) return;
    let ws: WebSocket | undefined;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let retry: ReturnType<typeof setTimeout> | undefined;
    let stopped = false;
    const connect = () => {
      ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/v1/ws`);
      ws.onmessage = () => {
        clearTimeout(timer);
        timer = setTimeout(() => qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'registry' && q.queryKey[0] !== 'capabilities' }), 400);
      };
      ws.onclose = () => {
        if (!stopped) retry = setTimeout(connect, 5000);
      };
    };
    connect();
    return () => {
      stopped = true;
      clearTimeout(timer);
      clearTimeout(retry);
      ws?.close();
    };
  }, [signedIn, qc]);
}
