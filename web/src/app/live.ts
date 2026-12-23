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
    /** Events may have been sent while the connection was down. */
    let missed = false;
    const refresh = () => {
      clearTimeout(timer);
      timer = setTimeout(() => qc.invalidateQueries({ predicate: (q) => q.queryKey[0] !== 'registry' && q.queryKey[0] !== 'capabilities' }), 400);
    };
    const connect = () => {
      ws = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/v1/ws`);
      ws.onopen = () => {
        if (missed) refresh();
        missed = false;
      };
      ws.onmessage = (e) => {
        const type = typeof e.data === 'string' ? (JSON.parse(e.data) as { type?: string }).type : undefined;
        // A live view sends one of these for every picture; the open window asks for the pictures itself.
        if (type?.startsWith('live.')) return;
        // Someone opening an editor changes nothing but the lock lists.
        if (type === 'lock.changed') void qc.invalidateQueries({ queryKey: ['locks'] });
        else refresh();
      };
      ws.onclose = () => {
        missed = true;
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
