import { expect, test } from './app';

type Item = { id: string; name: string };

/** The children on the dashboard: bars beside the numbers, a message, and the screen of the device in use. */
test('dashboard at a glance', async ({ app, page, context }) => {
  const children = (await app.api('GET', '/children')) as Item[];
  const alex = children.find((c) => c.name === 'Alex')!;
  let both = false;
  // Without a device in use the server says it.
  let others: object = { access: 'no_access' };
  await context.route('**/api/v1/live', async (route) => {
    const r = await route.fetch();
    const live = await r.json();
    const now = (childId: string, appLabel: string) => ({ childId, state: 'limited', appLabel, remainingSeconds: 1800, usedSeconds: 5400, bankedSeconds: 600, reportedAt: new Date().toISOString() });
    live.devices = [
      { ...live.devices[0], id: 'tablet', name: 'Kitchen tablet', os: 'android', connection: 'online', state: 'awake', battery: 80, now: now(alex.id, 'Video') },
      { ...live.devices[0], id: 'laptop', name: 'Laptop', os: 'windows', connection: both ? 'online' : 'asleep', state: both ? 'awake' : 'asleep', battery: 12, now: now(alex.id, 'Paint') },
      { ...live.devices[0], id: 'phone', name: 'Phone', os: 'ios', connection: 'online', state: 'awake', battery: 50, now: now(alex.id, 'Chess') },
    ];
    for (const c of live.children) Object.assign(c, c.id === alex.id ? { todaySeconds: 7200, usualSeconds: 3600, bankSeconds: 3600 } : { todaySeconds: 1800, usualSeconds: 0, bankSeconds: 0, ...others });
    await route.fulfill({ response: r, json: live });
  });
  await context.route('**/api/v1/devices/*/live/**', (route) => route.abort());
  await context.routeWebSocket('**/api/v1/devices/*/live/ws*', () => {});
  await context.route(/\/api\/v1\/devices\/(tablet|laptop)\//, (route) => route.fulfill({ status: 200, json: { id: 'x', status: 'done' } }));
  await page.goto('/dashboard');
  const main = page.getByRole('main');
  await expect(main.getByRole('img', { name: `1 of ${children.length} on a device now` })).toBeVisible();
  await expect(main.getByRole('img', { name: '2 Awake · 1 Asleep' })).toBeVisible();
  await expect(main.getByRole('img', { name: '30m left of 2h' })).toHaveCount(1); // one bar for the child, not one per device
  await expect(main.getByRole('img', { name: 'No access' }).first()).toBeVisible();
  await expect(main.getByText('0m', { exact: true })).toHaveCount((children.length - 1) * 2); // none left, and nothing in the bank
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-none.png`, fullPage: true });
  others = { access: 'unlimited' };
  await page.reload();
  await expect(main.getByRole('img', { name: 'No limit' })).toHaveCount((children.length - 1) * 2); // the sign and the bar
  await expect(main.getByText('usually 1h')).toBeVisible();
  await expect(main.getByRole('img', { name: 'Battery: 12%' })).toBeVisible();
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-dashboard.png`, fullPage: true });

  // Without a device in use there is nobody to write to and no screen.
  await expect(main.getByRole('button', { name: 'View', exact: true }).and(main.locator(':disabled'))).toHaveCount(children.length - 1);
  await main.getByRole('button', { name: 'Msg', exact: true }).and(main.locator(':enabled')).click();
  await expect(app.dialog().getByText(/^To: Alex \(Kitchen tablet\)/)).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);

  // One device that can show its screen: it opens at once, for watching only.
  const view = main.getByRole('button', { name: 'View', exact: true }).and(main.locator(':enabled'));
  const [tab] = await Promise.all([context.waitForEvent('page'), view.click()]);
  await expect(tab).toHaveURL(/\/screen\/tablet$/);
  await tab.close();

  // More than one: the parent picks.
  both = true;
  await page.reload();
  await view.click();
  if (process.env.SHOT) { await page.waitForTimeout(400); await page.screenshot({ path: `${process.env.SHOT}-pick.png` }); }
  await expect(app.dialog().getByRole('button', { name: /Phone/ })).toHaveCount(0);
  const [second] = await Promise.all([context.waitForEvent('page'), app.dialog().getByRole('button', { name: 'Laptop · Paint' }).click()]);
  await expect(second).toHaveURL(/\/screen\/laptop$/);
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await second.close();

  await page.setViewportSize({ width: 390, height: 844 });
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-dashboard-phone.png`, fullPage: true });
});
