import type { Worker } from '@playwright/test';
import { expect, test } from './app';

declare const self: ServiceWorkerGlobalScope & { seen: { title: string; body: string }[] };

/** What the server sends to a browser, and what its buttons do. */
test('a notification answers a request and links to it', async ({ app, page, context, baseURL }) => {
  await context.grantPermissions(['notifications'], { origin: baseURL });
  await page.goto('/children/requests');
  const sw: Worker = context.serviceWorkers()[0] ?? (await context.waitForEvent('serviceworker'));
  await page.evaluate(() => navigator.serviceWorker.ready.then(() => undefined));
  const waiting = (await app.api('GET', '/requests')) as { time: { id: string }[]; chores: { id: string }[] };
  const asked = waiting.time[0];
  expect(asked).toBeTruthy();
  const path = `/api/v1/requests/time/${asked.id}`;
  const url = `/children/requests?request=${asked.id}`;
  await sw.evaluate(([path, url]) => {
    const data = { title: 'Robin asks for more time', body: '15 minutes', url, tag: url, actions: [{ title: 'Approve', path, body: { approve: true }, done: 'Approved' }, { title: 'Reject', path, body: { approve: false }, done: 'Rejected' }] };
    self.dispatchEvent(new PushEvent('push', { data: JSON.stringify(data) }));
  }, [path, url]);
  const shown = () => sw.evaluate(async () => (await self.registration.getNotifications()).map((n) => ({ title: n.title, actions: ((n as unknown as { actions: { title: string }[] }).actions ?? []).map((a) => a.title) })));
  await expect.poll(shown).toEqual([{ title: 'Robin asks for more time', actions: ['Approve', 'Reject'] }]);

  // The link opens the question itself.
  await page.goto(url);
  await expect(app.dialog().getByRole('button', { name: 'Approve' })).toBeVisible();

  await sw.evaluate(async () => {
    const [notification] = await self.registration.getNotifications();
    self.dispatchEvent(new NotificationEvent('notificationclick', { notification, action: '1' }));
  });
  await expect.poll(async () => (await shown()).map((n) => n.title)).toEqual(['Rejected']);
  const all = (await app.api('GET', '/requests?all=true')) as { time: { id: string; status: string }[] };
  expect(all.time.find((r) => r.id === asked.id)?.status).toBe('denied');
});

test('a link opens the item it names', async ({ app, page }) => {
  const [device] = (await app.api('GET', '/devices')) as { id: string; name: string }[];
  await page.goto(`/devices?open=device:${device.id}`);
  await expect(app.dialog().getByRole('heading', { name: device.name })).toBeVisible();
  await expect(page).toHaveURL(/\/devices$/);
});
