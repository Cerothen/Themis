import { useQueryClient } from '@tanstack/react-query';
import { notifications } from '@mantine/notifications';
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
        const msg = JSON.parse(e.data) as { type: string; data?: { id?: string; deviceId?: string; childName?: string; minutes?: number } };
        if (msg.type.startsWith('device.')) qc.invalidateQueries({ queryKey: ['devices'] });
        if (msg.type.startsWith('time_request.')) qc.invalidateQueries({ queryKey: ['time-requests'] });
        if (msg.type === 'temp_window.changed') qc.invalidateQueries({ queryKey: ['temp-windows'] });
        if (msg.type.startsWith('child.')) qc.invalidateQueries({ queryKey: ['children'] });
        if (msg.type.startsWith('chore.')) qc.invalidateQueries({ queryKey: ['chore-checks'] });
        if (msg.type === 'device.tier_dropped') {
          const d = msg.data as { name?: string; to?: string };
          notifications.show({
            color: 'orange',
            title: `${d.name ?? 'A tablet'} has less control now`,
            message: `Control level is now ${(d.to ?? '').replace('_', ' ')}. Someone may have turned a permission off.`,
            autoClose: false,
          });
        }
        if (msg.type === 'time_request.created') {
          const r = msg.data as { childName?: string; minutes?: number };
          notifications.show({
            title: 'Request for more time',
            message: `${r.childName ?? 'A child'} asks for ${r.minutes ?? '?'} min. Answer on the dashboard.`,
            autoClose: 15_000,
          });
        }
        if (msg.type === 'device.silent' || msg.type === 'device.back') {
          const d = msg.data as { name?: string };
          notifications.show({
            color: msg.type === 'device.silent' ? 'red' : 'green',
            title: msg.type === 'device.silent' ? `${d.name ?? 'A tablet'} has gone quiet` : `${d.name ?? 'A tablet'} is back`,
            message: msg.type === 'device.silent' ? 'It has not checked in for a while.' : 'It checked in again.',
            autoClose: msg.type === 'device.silent' ? false : 8_000,
          });
        }
        if (msg.type === 'call.emergency') {
          const c = msg.data as { deviceName?: string; number?: string };
          notifications.show({
            color: 'red',
            title: `Emergency call from ${c.deviceName ?? 'a tablet'}`,
            message: `${c.number ?? 'An emergency number'} was called. Call rules are off on that device for 2 hours.`,
            autoClose: false,
          });
          qc.invalidateQueries({ queryKey: ['call-report'] });
        }
        if (msg.type === 'chore.done') {
          const c = msg.data as { childName?: string; choreName?: string };
          notifications.show({
            title: 'Chore done',
            message: `${c.childName ?? 'A child'} says they did: ${c.choreName ?? ''}. Check it on the dashboard.`,
            autoClose: 15_000,
          });
        }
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
