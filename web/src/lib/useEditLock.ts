import { useCallback, useEffect, useRef, useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { ApiError } from '../api/errors';

export type LockState = 'acquiring' | 'held' | 'locked' | 'expired' | 'error';
/** How often to look at a lock that lasts `ttl`: at most every 2 minutes, five times per lock. */
export const checkEvery = (ttl: number) => Math.min(2 * 60_000, Math.max(5_000, ttl / 5));

/**
 * Takes the edit lock on an item while its editor is open. Renews it at most every
 * 2 minutes and only while the person is active. A locked item opens read-only; on expiry the editor
 * is disabled and the caller shows the no-timeout notice.
 */
export function useEditLock(kind: string, id: string | null, dirty: boolean) {
  const [state, setState] = useState<LockState>(id ? 'acquiring' : 'held');
  const [info, setInfo] = useState<Schemas['LockInfo'] | null>(null);
  const activeSince = useRef(Date.now());
  const dirtyRef = useRef(dirty);
  const heldRef = useRef(false);
  const expiresRef = useRef(0);
  const renewedRef = useRef(0);
  dirtyRef.current = dirty;

  const acquire = useCallback(
    async (takeOver = false) => {
      if (!id) return;
      try {
        const l = await unwrap(api.POST('/api/v1/locks', { body: { kind, id, takeOver } }));
        setInfo(l);
        heldRef.current = true;
        expiresRef.current = Date.parse(l.expiresAt);
        renewedRef.current = Date.now();
        setState('held');
      } catch (e) {
        if (e instanceof ApiError && e.status === 409) {
          heldRef.current = false;
          setState('locked');
          const cur = await api.GET('/api/v1/locks/{kind}/{id}', { params: { path: { kind, id } } });
          if (cur.data) setInfo(cur.data);
        } else setState('error');
      }
    },
    [kind, id],
  );

  useEffect(() => {
    if (!id) return;
    void acquire();
    const mark = () => (activeSince.current = Date.now());
    const evs = ['pointerdown', 'keydown', 'wheel', 'touchstart'] as const;
    evs.forEach((e) => window.addEventListener(e, mark, { passive: true }));
    let tick: ReturnType<typeof setTimeout>;
    const check = () => {
      tick = setTimeout(check, checkEvery(expiresRef.current - renewedRef.current));
      if (!heldRef.current) return;
      if (Date.now() > expiresRef.current) {
        heldRef.current = false;
        setState('expired');
        return;
      }
      // Renew only if there was activity since the last renewal.
      if (activeSince.current > renewedRef.current) void acquire();
    };
    tick = setTimeout(check, 5_000);
    const beacon = () => {
      if (heldRef.current && !dirtyRef.current) navigator.sendBeacon(`/api/v1/locks/${encodeURIComponent(kind)}/${encodeURIComponent(id)}/release`);
    };
    window.addEventListener('pagehide', beacon);
    return () => {
      evs.forEach((e) => window.removeEventListener(e, mark));
      window.removeEventListener('pagehide', beacon);
      clearTimeout(tick);
      if (heldRef.current) void api.DELETE('/api/v1/locks/{kind}/{id}', { params: { path: { kind, id } } });
      heldRef.current = false;
    };
  }, [kind, id, acquire]);

  return { state, info, readOnly: !!id && state !== 'held', reacquire: () => acquire(false), takeOver: () => acquire(true) };
}
