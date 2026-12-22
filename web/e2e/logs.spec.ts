import { expect, test } from './app';

/** The Logs tab against a device played by the test: only debug builds have it. */
test('log of a debug build: live, filtered, copied whole', async ({ app, page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const line = (n: number, level = 'D') => `2026-12-21T10:00:${String(n % 60).padStart(2, '0')}.000Z ${level} Enforcer: line ${n}`;
  const lines = Array.from({ length: 500 }, (_, i) => line(i, i === 250 ? 'E' : 'D'));
  let asked = 0;
  await page.route('**/api/v1/devices/*/status', async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), debugBuild: true } });
  });
  await page.route('**/api/v1/devices/*/commands', async (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    expect(route.request().postDataJSON()).toMatchObject({ kind: 'start_logs' });
    asked++;
    await route.fulfill({ status: 201, json: {} });
  });
  await page.route('**/api/v1/devices/*/logs*', (route) => {
    const after = Number(new URL(route.request().url()).searchParams.get('after') ?? 0);
    return route.fulfill({ json: { epoch: 1, next: lines.length, lines: lines.slice(after), receiving: true, at: new Date().toISOString() } });
  });

  await page.goto('/devices');
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  await app.dialog().getByRole('tab', { name: 'Logs' }).click();
  expect(asked).toBe(0);
  await app.dialog().getByRole('button', { name: 'Connect' }).click();
  const log = page.getByRole('log');
  await expect(log.getByText('line 499')).toBeVisible();
  expect(asked).toBeGreaterThan(0);

  lines.push(line(500));
  await expect(log.getByText('line 500')).toBeVisible();
  // Scrolling back stops the following; new lines don't pull the view down.
  await log.evaluate((e) => { e.scrollTop = 0; });
  await expect(log.getByText('line 0', { exact: false }).first()).toBeVisible();
  lines.push(line(501));
  await expect(page.getByText('502 lines')).toBeVisible();
  await expect(log.getByText('line 501')).toHaveCount(0);
  await app.button('Jump to the newest line').click();
  await expect(log.getByText('line 501')).toBeVisible();

  await page.getByLabel('Find in the log').fill('line 250');
  await expect(log.locator('div > div')).toHaveCount(1);
  await app.button('Copy all').click();
  await expect(page.getByText('copied', { exact: false }).first()).toBeVisible();
  expect((await page.evaluate(() => navigator.clipboard.readText())).split('\n')).toHaveLength(502);
});
