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
      icon: '/icon.svg',
      data: { url: msg.url || '/' },
      requireInteraction: true,
      // Urgent (emergency calls): long vibration, alert again even with the same tag.
      ...(msg.urgent ? { vibrate: [500, 200, 500, 200, 500, 200, 1000], renotify: !!msg.tag, silent: false } : {}),
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const url = new URL(event.notification.data?.url || '/', self.location.origin).href;
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((list) => {
      for (const c of list) {
        if (c.url.startsWith(self.location.origin) && 'focus' in c) {
          c.navigate(url);
          return c.focus();
        }
      }
      return self.clients.openWindow(url);
    }),
  );
});
