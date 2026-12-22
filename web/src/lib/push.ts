import { api, unwrap } from '../api/client';

/** What a notification target needs to reach one browser (service `browser`). */
export type BrowserConfig = { browser: string; endpoint: string; p256dh: string; auth: string };

export const pushSupported = () => 'serviceWorker' in navigator && 'PushManager' in window;

/** VAPID keys come as base64url; the browser wants bytes. */
export function keyBytes(key: string) {
  const b = atob(key.replace(/-/g, '+').replace(/_/g, '/') + '==='.slice((key.length + 3) % 4));
  return Uint8Array.from(b, (c) => c.charCodeAt(0));
}

/** "Chrome, Windows": enough to tell a family's browsers apart. */
export function browserName(ua: string) {
  const browser = /Edg/.test(ua) ? 'Edge' : /OPR\//.test(ua) ? 'Opera' : /SamsungBrowser/.test(ua) ? 'Samsung Internet' : /Firefox|FxiOS/.test(ua) ? 'Firefox' : /Chrome|CriOS/.test(ua) ? 'Chrome' : /Safari/.test(ua) ? 'Safari' : '';
  const os = /Android/.test(ua) ? 'Android' : /iPhone|iPad/.test(ua) ? 'iOS' : /Windows/.test(ua) ? 'Windows' : /Mac OS/.test(ua) ? 'macOS' : /CrOS/.test(ua) ? 'ChromeOS' : /Linux/.test(ua) ? 'Linux' : '';
  return [browser, os].filter(Boolean).join(', ') || 'Browser';
}

/** The push address of this browser, or null when it has none yet. */
export async function currentEndpoint() {
  if (!pushSupported()) return null;
  return (await (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription())?.endpoint ?? null;
}

/** Asks for permission when needed and returns this browser as target settings. */
export async function subscribe(): Promise<BrowserConfig> {
  const reg = await navigator.serviceWorker.ready;
  const { publicKey } = await unwrap(api.GET('/api/v1/notify/push'));
  const s = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(publicKey) });
  const keys = s.toJSON().keys;
  return { browser: browserName(navigator.userAgent), endpoint: s.endpoint, p256dh: keys?.p256dh ?? '', auth: keys?.auth ?? '' };
}

/** Ends this browser's subscription, after its target was removed. */
export async function unsubscribe(endpoint: string) {
  const s = await (await navigator.serviceWorker.getRegistration())?.pushManager.getSubscription();
  if (s && s.endpoint === endpoint) await s.unsubscribe();
}
