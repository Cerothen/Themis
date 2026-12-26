import access from './access.json';

/**
 * Every request of the app goes through here. A server at home often sits behind something that
 * counts refused requests and blocks who makes them (fail2ban), so the app doesn't make a request
 * whose refusal it knows beforehand: such a call is answered here, as the server would.
 *
 * - What a person may read is in access.json, which a test of the server makes from its routes.
 * - A refused read isn't asked again until the person's permissions change.
 * - Once signed out, only the sign-in is asked.
 * - After a pause the first read goes alone. The connection is gone by then, and a whole page of
 *   requests sent while a new one opens is answered "425 Too Early" by some proxies; while the
 *   server can't be reached there is one try instead of a page of them.
 * - Told "too early" (425) or "too many" (429), everything pauses, then one request goes alone.
 */
const PREFIX = '/api/v1';
/** Browsers and servers give an idle HTTP/3 connection up after about 30 seconds. */
const QUIET_MS = 20_000;
/** A read that takes long, such as one that waits for news, doesn't hold up the others. */
const ALONE_MS = 3_000;

/** The pause after "too early" doubles from the first to the longest. */
const FIRST_PAUSE_MS = 1_000;
const LONGEST_PAUSE_MS = 30_000;
/** How often one request is sent again before the page hears of the refusal. */
const AGAIN = 3;

export interface Person { isAdmin: boolean; permissions?: string[] | null; itemPermissions?: Record<string, string[] | null> }

/**
 * The permissions a person holds, or those for one child or device. An item that the answer of
 * /me doesn't know yet, because it was just added, goes by all of them.
 */
export const held = (p: Person, id?: string | null) => (id && !p.isAdmin && p.itemPermissions?.[id]) || p.permissions;

const rules = Object.entries(access as Record<string, string[]>).map(([path, any]) => ({ parts: path.split('/'), any }));
let who: Person | undefined;
let known = '';
let signedOut = false;
const refused = new Set<string>();
let heard = 0;
let pauses = 0;
let pausedUntil = 0;
let trying = 0;
let alone: Promise<boolean> | undefined;
let onSignedOut = () => {};
let onBuild: (build: string | null) => void = () => {};

/** Whether this person may read a path below /api/v1; true for what isn't in the list. */
export function mayRead(p: Person, path: string): boolean {
  if (p.isAdmin) return true;
  const parts = path.split('/');
  const fits = rules.filter((r) => r.parts.length === parts.length && r.parts.every((x, i) => x === parts[i] || x === '{}'));
  // An exact name comes before a placeholder: /custom-games/sessions is not a game.
  const best = fits.sort((a, b) => a.parts.filter((x) => x === '{}').length - b.parts.filter((x) => x === '{}').length)[0];
  if (!best) return true;
  const id = parts[1] === 'children' || parts[1] === 'devices' ? parts[2] : undefined;
  const mine = held(p, id);
  return best.any.some((perm) => mine?.includes(perm));
}

/** Told by useMe who is signed in, null for nobody. */
export function setPerson(p: Person | null) {
  signedOut = !p;
  who = p ?? undefined;
  const now = JSON.stringify([p?.isAdmin, p?.permissions, p?.itemPermissions]);
  if (now !== known) refused.clear();
  known = now;
}

/** Called once when the server says that nobody is signed in any more. */
export const whenSignedOut = (f: () => void) => { onSignedOut = f; };

/** Called with every answer: the version of the web app that the server has (lib/webUpdate.ts). */
export const whenBuildSeen = (f: (build: string | null) => void) => { onBuild = f; };

const answer = (status: number, detail: string) => new Response(JSON.stringify({ status, detail }), { status, headers: { 'Content-Type': 'application/problem+json' } });
const open = (path: string) => path === '/me' || path.startsWith('/auth/') || path === '/branding';

export async function http(req: Request): Promise<Response> {
  const url = new URL(req.url);
  const path = url.pathname.startsWith(PREFIX) ? url.pathname.slice(PREFIX.length) : url.pathname;
  if (signedOut && !open(path)) return answer(401, 'unauthenticated');
  if (req.method !== 'GET') {
    const r = await paced(req);
    heard = Date.now();
    if (r.ok && path.startsWith('/auth/')) signedOut = false;
    return r;
  }
  if (refused.has(path) || (who && !mayRead(who, path))) return answer(403, 'forbidden');
  return inTurn(async () => {
    if (signedOut && !open(path)) return answer(401, 'unauthenticated'); // found out while this one waited
    const r = await paced(req);
    if (r.status === 403) refused.add(path);
    if (r.status === 401 && !open(path) && !signedOut) {
      signedOut = true;
      onSignedOut();
    }
    return r;
  }, req.signal);
}

/**
 * Sends a request, and again after a pause when it came too early or too often. A 425 says that
 * nothing was done with it (RFC 8470), so a change may go again too. A 429 to a change is the
 * server's own word, about wrong passwords, and is for the page.
 */
async function paced(req: Request): Promise<Response> {
  for (let n = 0; ; n++) {
    while (pauses && (Date.now() < pausedUntil || Date.now() - trying < ALONE_MS)) {
      await new Promise((r) => { setTimeout(r, Math.max(pausedUntil - Date.now(), 100)); });
      req.signal.throwIfAborted();
    }
    const sent = Date.now();
    const first = pauses > 0;
    if (first) trying = sent;
    try {
      const r = await fetch(n < AGAIN ? req.clone() : req);
      onBuild(r.headers.get('X-Web-Build'));
      const slower = r.status === 425 || (r.status === 429 && req.method === 'GET');
      // Answers to what was sent before the pause say nothing new.
      if (sent >= pausedUntil) {
        if (slower) {
          const asked = Number(r.headers.get('Retry-After')) * 1000 || 0;
          pausedUntil = Date.now() + Math.min(Math.max(asked, FIRST_PAUSE_MS * 2 ** pauses), LONGEST_PAUSE_MS);
          pauses++;
        } else pauses = 0;
      }
      if (!slower || n >= AGAIN) return r;
    } finally {
      if (first) trying = 0;
    }
  }
}

/** Sends a read; after a pause or a failure only one at first. */
async function inTurn(send: () => Promise<Response>, signal: AbortSignal): Promise<Response> {
  if (alone) {
    const reached = await Promise.race([alone, new Promise<boolean>((r) => { setTimeout(() => r(true), ALONE_MS); })]);
    signal.throwIfAborted();
    if (!reached) throw new TypeError('the server could not be reached');
  } else if (Date.now() - heard > QUIET_MS) {
    let done!: (reached: boolean) => void;
    const mine = new Promise<boolean>((r) => { done = r; });
    alone = mine;
    try {
      const r = await send();
      heard = Date.now();
      done(true);
      return r;
    } catch (e) {
      done(signal.aborted); // one that was called off says nothing about the server
      throw e;
    } finally {
      if (alone === mine) alone = undefined;
    }
  }
  try {
    const r = await send();
    heard = Date.now();
    return r;
  } catch (e) {
    if (!signal.aborted) heard = 0;
    throw e;
  }
}

/** The network or the page was away: the next read finds out alone whether the connection still stands. */
const away = () => { heard = 0; };
if (typeof window !== 'undefined') {
  window.addEventListener('online', away);
  document.addEventListener('visibilitychange', () => { if (document.hidden) away(); });
}
