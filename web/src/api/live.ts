import { useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';

/** Opens the guardian event socket and refreshes affected queries. Reconnects with backoff. */
export function useLiveEvents(enabled: boolean) {
  const qc = useQueryClient();
  useEffect(() => {
    if (!enabled) return;
    let ws: WebSocket | null = null;
    let stopped = false;
    let delay = 1000;
    let timer: ReturnType<typeof setTimeout>;
    const connect = () => {
      const proto = location.protocol === 'https:' ? 'wss' : 'ws';
      ws = new WebSocket(`${proto}://${location.host}/api/v1/ws`);
      ws.onopen = () => (delay = 1000);
      ws.onmessage = (e) => {
        const msg = JSON.parse(e.data) as { type: string; data?: { id?: string; deviceId?: string } };
        if (msg.type.startsWith('device.')) qc.invalidateQueries({ queryKey: ['devices'] });
        if (msg.type === 'screenshot.created') qc.invalidateQueries({ queryKey: ['screenshots', msg.data?.deviceId] });
        if (msg.type === 'command.updated') qc.invalidateQueries({ queryKey: ['commands', msg.data?.deviceId] });
      };
      ws.onclose = () => {
        if (stopped) return;
        timer = setTimeout(connect, delay);
        delay = Math.min(delay * 2, 30_000);
      };
    };
    connect();
    return () => {
      stopped = true;
      clearTimeout(timer);
      ws?.close();
    };
  }, [enabled, qc]);
}
