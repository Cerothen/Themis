/**
 * Keeps an open page at the version of the web app that the server has. Every answer of the API names
 * that version (`X-Web-Build`); the page carries its own (vite.config.ts). When they differ, the
 * service worker fetches the new files first, because until then loading the page again only gives
 * the old one. Then the page loads itself again as soon as that disturbs nobody.
 */

/** How long nobody may have touched the page, so that it doesn't change under somebody's finger. */
export const IDLE_MS = 10_000;
const LOOK_MS = 2_000;
/** Fetching the new files may take this long before the page is loaded again regardless. */
const FETCH_MS = 60_000;
/** A page that is still the old one afterwards, say from a cache on the way, isn't loaded again for this long. */
const AGAIN_MS = 10 * 60_000;
const KEY = 'web-update';
/** Around fields whose change is saved, or used, at once: nothing typed there can get lost. */
const SAVED = '[data-saved]';
const FIELD = 'input, textarea, select, label, [contenteditable], [role=slider]';

export const ownBuild = () => document.querySelector<HTMLMetaElement>('meta[name="web-build"]')?.content ?? '';

export interface Hooks {
  /** Something is being saved or uploaded. */
  busy: () => boolean;
  /** The new version is there, but the page is in use. */
  offer: (now: () => void) => void;
  reload?: () => void;
}

export function webUpdater({ busy, offer, reload = () => location.reload() }: Hooks) {
  const own = ownBuild();
  let wanted = '';
  let ready = false;
  let offered = false;
  let touched = 0;
  let typed = false;

  const touch = (e: Event) => {
    touched = Date.now();
    if (e.target instanceof Element && e.target.closest(FIELD) && !e.target.closest(SAVED)) typed = true;
  };
  window.addEventListener('pointerdown', touch, { capture: true, passive: true });
  window.addEventListener('keydown', touch, { capture: true, passive: true });

  // Somebody may be watching the live screen without touching it, so only one just opened counts as free.
  const quiet = () => !touched || (!location.pathname.startsWith('/screen/') && Date.now() - touched > IDLE_MS);
  const free = () => !typed && !busy() && quiet() && !document.querySelector('[role=dialog], [role=alertdialog]');
  const go = () => {
    sessionStorage.setItem(KEY, JSON.stringify([wanted, Date.now()]));
    reload();
  };
  const look = () => {
    if (!ready) return;
    if (free()) {
      ready = false;
      go();
    } else if (!offered) {
      offered = true;
      offer(go);
    }
  };

  return {
    /** An answer of the server named the version it has. */
    async seen(build: string | null) {
      if (!own || !build || build === own || wanted) return;
      const [last, at] = JSON.parse(sessionStorage.getItem(KEY) ?? '["",0]') as [string, number];
      if (last === build && Date.now() - at < AGAIN_MS) return;
      wanted = build;
      await fetchNew().catch(() => undefined);
      ready = true;
      look();
      setInterval(look, LOOK_MS);
    },
    /** Another page was opened: what was typed on the last one is gone or saved. */
    moved() {
      typed = false;
      touched = 0;
      look();
    },
  };
}

/** Has the service worker, if there is one, fetch the new version, and waits until it is in charge. */
async function fetchNew() {
  const reg = await navigator.serviceWorker?.getRegistration();
  if (!reg) return;
  await reg.update();
  const next = reg.installing ?? reg.waiting;
  if (!next) return;
  await new Promise<void>((done) => {
    const look = () => { if (next.state === 'activated' || next.state === 'redundant') done(); };
    next.addEventListener('statechange', look);
    setTimeout(done, FETCH_MS);
    look();
  });
}
