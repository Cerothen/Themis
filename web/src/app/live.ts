import { useQueryClient, type Query } from '@tanstack/react-query';
import { useEffect } from 'react';
import { useMe } from '../api/hooks';

/** What never changes while the page is open, or is renewed on its own. */
const FIXED = new Set(['registry', 'capabilities', 'permissions', 'auth-config', 'maps', 'templates', 'help', 'help-search', 'notify-services', 'push-endpoint']);
/** Time between two refreshes: a device that is in use sends several events a second. */
const APART_MS = 2_000;
const RETRY_MS = 5_000;
const RETRY_MAX_MS = 60_000;

type News = { type?: string; data?: { kind?: string } };

/** Whether an event can have changed what a query holds, by the first part of its key. */
export function touches(news: News, key: unknown): boolean {
  if (typeof key !== 'string' || FIXED.has(key)) return false;
  const kind = news.type === 'entity.changed' ? news.data?.kind : undefined;
  if (key === 'me') return ['user', 'group', 'child', 'device'].includes(kind ?? '');
  if (key === 'branding') return kind === 'settings';
  // The lists of policies, groups, games and so on only change when somebody edits them.
  if (key.startsWith('/') && key !== '/devices') return news.type === 'entity.changed';
  return true;
}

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
    let wait = RETRY_MS;
    let refreshed = 0;
    let news: News[] = [];
    /** Events may have been sent while the connection was down. */
    let missed = false;
    const refresh = (n: News) => {
      news.push(n);
      timer ??= setTimeout(() => {
        const all = news;
        news = [];
        timer = undefined;
        refreshed = Date.now();
        void qc.invalidateQueries({ predicate: (q) => all.some((x) => touches(x, q.queryKey[0])) });
      }, Math.max(400, refreshed + APART_MS - Date.now()));
    };
    const connect = () => {
      clearTimeout(retry);
      let opened = 0;
      const mine = new WebSocket(`${location.protocol === 'https:' ? 'wss' : 'ws'}://${location.host}/api/v1/ws`);
      ws = mine;
      mine.onopen = () => {
        opened = Date.now();
        wait = RETRY_MS;
        // What was fetched since, because the page came back to the front, is new enough.
        if (missed) void qc.invalidateQueries({ predicate: (q: Query) => !FIXED.has(String(q.queryKey[0])) && q.state.dataUpdatedAt < opened - 5_000 });
        missed = false;
      };
      mine.onmessage = (e) => {
        const n: News = typeof e.data === 'string' ? (JSON.parse(e.data) as News) : {};
        // The open window gets the pictures of a live view itself.
        if (n.type?.startsWith('live.')) return;
        // Someone opening an editor changes nothing but the lock lists.
        if (n.type === 'lock.changed') void qc.invalidateQueries({ queryKey: ['locks'] });
        else refresh(n);
      };
      mine.onclose = () => {
        ws = undefined;
        missed = true;
        if (stopped) return;
        // Refused rather than lost: perhaps nobody is signed in any more.
        if (!opened) void qc.invalidateQueries({ queryKey: ['me'] });
        retry = setTimeout(() => { if (!document.hidden) connect(); }, wait);
        wait = Math.min(wait * 2, RETRY_MAX_MS);
      };
    };
    // A page in the background doesn't try again; it does as soon as somebody looks at it.
    const seen = () => { if (!document.hidden && !ws) connect(); };
    document.addEventListener('visibilitychange', seen);
    connect();
    return () => {
      stopped = true;
      document.removeEventListener('visibilitychange', seen);
      clearTimeout(timer);
      clearTimeout(retry);
      ws?.close();
    };
  }, [signedIn, qc]);
}
