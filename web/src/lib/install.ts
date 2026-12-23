import { useSyncExternalStore } from 'react';

/** Chrome and Edge announce once that the page can be installed, before anything is drawn. */
interface InstallEvent extends Event { prompt(): Promise<{ outcome: 'accepted' | 'dismissed' }> }

let offer: InstallEvent | null = null;
const listeners = new Set<() => void>();
const set = (v: InstallEvent | null) => { offer = v; listeners.forEach((f) => f()); };
window.addEventListener('beforeinstallprompt', (e) => { e.preventDefault(); set(e as InstallEvent); });
window.addEventListener('appinstalled', () => set(null));

/** Whether the page already runs as an app of its own. */
export const runsAsApp = () => window.matchMedia?.('(display-mode: standalone)').matches || (navigator as { standalone?: boolean }).standalone === true;

/** Opens the browser's own question, or null where the browser has none and the person has to use its menu. */
export function useInstall(): (() => void) | null {
  const e = useSyncExternalStore((f) => { listeners.add(f); return () => listeners.delete(f); }, () => offer);
  // The browser takes each event for one question only.
  return e && (() => { void e.prompt().finally(() => set(null)); });
}
