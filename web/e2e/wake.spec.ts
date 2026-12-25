import { expect, test } from './app';

/** Wake-ups by push: followed until the device answers, and shown when they fail. */
test('a wake-up without an answer is told, an answered one too', async ({ app, page }) => {
  const now = () => new Date().toISOString();
  let wakeups: Record<string, unknown> = { missed: 0, answered: true, sentAt: now(), app: 'Pusher', limited: true };
  await page.route('**/api/v1/devices/*/status', async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), connection: 'asleep', wake: 'unifiedpush', lastSeenAt: '2026-01-01T00:00:00.000Z', wakeups } });
  });
  await page.route('**/api/v1/devices/*/wake', (route) => {
    wakeups = { missed: 0, sentAt: now(), app: 'Pusher' };
    return route.fulfill({ json: { result: 'sent' } });
  });
  await page.goto('/devices');
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  await app.tab('Status');
  await expect(page.getByText('Battery saving can cut off Pusher')).toBeVisible();

  await app.button('Wake').click();
  await expect(page.getByText('Wake-up sent. Waiting for the device.')).toBeVisible();
  await expect(page.getByText(/, waiting for the device/)).toBeVisible();
  wakeups = { ...wakeups, answered: false, missed: 2, error: 'push service answered 507' };
  await expect(page.getByText('The device did not answer')).toBeVisible();
  await expect(page.getByText('The last 2 wake-ups got no answer')).toBeVisible();
  await expect(page.getByText('On the device, Pusher hasn’t been connected')).toBeVisible();

  await app.button('Wake').click();
  await expect(page.getByText('Wake-up sent. Waiting for the device.')).toBeVisible();
  wakeups = { ...wakeups, answered: true };
  await expect(page.getByText(/The device answered after \d+ s/)).toBeVisible();
  await expect(page.getByText('The last 2 wake-ups')).toBeHidden();
});
