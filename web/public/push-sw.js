/* Web Push handler, imported by the generated service worker (vite.config.ts importScripts). */
self.addEventListener('push', (event) => {
  let msg = { title: 'Notification', body: '' };
  try {
    msg = event.data ? event.data.json() : msg;
  } catch {
    msg.body = event.data ? event.data.text() : '';
  }
  event.waitUntil(
    self.registration.showNotification(msg.title, {
      body: msg.body,
      tag: msg.tag,
      icon: '/app-icon',
      data: { url: msg.url || '/', actions: msg.actions || [] },
      // Buttons that answer right here; the browser shows at most two.
      actions: (msg.actions || []).map((a, i) => ({ action: String(i), title: a.title })),
      requireInteraction: true,
      // Urgent (emergency calls): long vibration, alert again even with the same tag.
      ...(msg.urgent ? { vibrate: [500, 200, 500, 200, 500, 200, 1000], renotify: !!msg.tag, silent: false } : {}),
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  const n = event.notification;
  n.close();
  const action = n.data?.actions?.[Number(event.action || NaN)];
  if (action?.path) event.waitUntil(answer(n, action));
  else event.waitUntil(openPage(action?.url || n.data?.url));
});

/** Sends what a button stands for with the person's own sign-in. If that fails, the page opens. */
async function answer(n, action) {
  const r = await fetch(action.path, {
    method: 'POST', credentials: 'same-origin',
    ...(action.body ? { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(action.body) } : {}),
  }).catch(() => null);
  if (!r?.ok) return openPage(n.data.url);
  return self.registration.showNotification(action.done || action.title, { body: n.title, tag: n.tag, icon: '/app-icon', silent: true, data: { url: n.data.url } });
}

function openPage(path) {
  const to = new URL(path || '/', self.location.origin);
  const url = to.origin === self.location.origin ? to.href : self.location.origin;
  return (
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((list) => {
      for (const c of list) {
        if (c.url.startsWith(self.location.origin) && 'focus' in c) {
          c.navigate(url);
          return c.focus();
        }
      }
      return self.clients.openWindow(url);
    })
  );
}

// The lock release sent while a page closes (useEditLock.ts) is lost unless this
// worker sends it: Chromium drops requests a closing page hands to its worker unanswered.
self.addEventListener('fetch', (e) => {
  if (e.request.method === 'POST' && /^\/api\/v1\/locks\/.+\/release$/.test(new URL(e.request.url).pathname)) {
    const sent = fetch(e.request.url, { method: 'POST', credentials: 'same-origin' });
    e.waitUntil(sent.catch(() => undefined));
    e.respondWith(sent);
  }
});
