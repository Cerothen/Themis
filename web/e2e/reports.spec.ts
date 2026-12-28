import { expect, test } from './app';

test('usage of several children, with and without the system', async ({ app }) => {
  const { page } = app;
  await page.goto('/reports/usage');
  const apps = page.getByRole('group', { name: 'By app' }).locator('table');
  const total = apps.locator('tfoot');
  await expect(apps.getByText('org.example.video').first()).toBeVisible();
  await expect(apps.getByText('Home screen')).toHaveCount(0);
  await expect(total).toContainText('100%');
  const one = await total.innerText();

  await page.getByRole('switch', { name: 'Show system' }).click({ force: true });
  await expect(apps.getByText('Home screen')).toBeVisible();
  await expect(total).not.toHaveText(one);
  await expect(total).toContainText('100%');
  await page.getByRole('switch', { name: 'Show system' }).click({ force: true });
  await expect(apps.getByText('Home screen')).toHaveCount(0);

  // The names already chosen cover the field's own input.
  await page.getByRole('combobox', { name: 'Children' }).press('ArrowDown');
  await page.getByRole('option', { name: 'Sam' }).click();
  await expect.poll(() => total.innerText()).not.toBe(one);
});

test('filters and pages of the report tables', async ({ app }) => {
  const { page } = app;
  const at = (n: number) => new Date(Date.now() - n * 60_000).toISOString();
  await page.route('**/api/v1/reports/learning*', (route) => route.fulfill({ json: {
    days: [], types: [],
    rounds: Array.from({ length: 60 }, (_, n) => ({
      id: `r${n}`, gameId: n % 2 ? 'counting' : 'spelling', grade: String(n % 3), playedAt: at(n), prompt: `Task ${n}`,
      passed: n % 5 !== 0, skipped: false, revoked: false, arcade: false, awardedSeconds: 60,
    })),
  } }));
  await page.goto('/reports/learning');
  const box = page.getByRole('group', { name: 'Rounds played' });
  const rows = box.locator('tbody tr');
  await expect(rows).toHaveCount(25);
  await expect(box.getByText('1–25 of 60')).toBeVisible();
  await expect(rows.first()).toContainText('Task 0'); // the newest
  await box.getByRole('button', { name: 'Next page' }).click();
  await expect(box.getByText('26–50 of 60')).toBeVisible();

  // A filter starts at the first page again.
  await box.getByRole('combobox', { name: 'Result' }).click();
  await page.getByRole('option', { name: 'Wrong' }).click();
  await expect(rows).toHaveCount(12);
  await box.getByRole('combobox', { name: 'Grade' }).click();
  await page.getByRole('option', { name: '0', exact: true }).click();
  await expect(rows).toHaveCount(4);
  await box.getByRole('button', { name: 'Clear all' }).click();

  await box.getByRole('combobox', { name: 'Rows per page' }).click();
  await page.getByRole('option', { name: '10', exact: true }).click();
  await expect(rows).toHaveCount(10);
  await page.reload();
  await expect(rows).toHaveCount(10);
});

test('the timeline says when apps were open', async ({ app }) => {
  const { page } = app;
  const day = new Date().toISOString().slice(0, 10);
  const span = (pkg: string, label: string, start: string, end: string, counted: boolean, system = false) =>
    ({ childId: 'x', deviceId: 'd', device: 'Kitchen tablet', package: pkg, label, system, start: `${day}T${start}Z`, end: `${day}T${end}Z`, counted });
  const at = (time: string) => `${day}T${time}Z`;
  const lane = { childId: 'x', deviceId: 'd' };
  await page.route('**/api/v1/reports/app-times*', (route) => route.fulfill({ json: { more: false, times: [
    span('org.home', 'Home screen', '09:59:50', '10:00:00', false, true),
    span('org.film', 'Films', '10:00:00', '10:20:05', true),
    span('org.film', 'Films', '10:20:05', '10:30:00', false),
    span('org.draw', 'Drawing', '18:00:00', '18:00:42', true),
  ], policies: [
    { ...lane, policyId: 'k', name: 'Kids', position: 1, triggered: false, start: at('00:00:00'), end: at('20:00:00') },
    { ...lane, policyId: 'c', name: 'In the car', position: 0, triggered: true, triggers: [{ kind: 'bluetooth_seen', name: 'Car' }], start: at('10:10:00'), end: at('10:40:00') },
  ], windows: [
    { ...lane, ref: 'week/0/x', name: 'Weekdays', mode: 'time_limited', start: at('09:00:00'), end: at('10:15:00') },
    { ...lane, ref: 'car/0/x', name: 'Trips', mode: 'unlimited', start: at('10:15:00'), end: at('10:40:00') },
    { ...lane, ref: 'week/0/x', name: 'Weekdays', mode: 'time_limited', start: at('10:40:00'), end: at('20:00:00') },
    { ...lane, ref: 'outside/x', mode: 'no_access', start: at('20:00:00'), end: at('23:59:00') },
  ] } }));
  await page.goto('/reports/usage');
  // Every report starts with today.
  await expect(page.getByLabel('From')).toHaveValue(await page.getByLabel('To').inputValue());
  const box = page.getByRole('group', { name: 'Timeline' });
  const rows = box.locator('tbody tr');
  await expect(rows).toHaveCount(2);
  await expect(rows.last()).toContainText('Films');
  await expect(rows.last()).toContainText('30m');
  await expect(rows.last()).toContainText('20m 5s');

  // It opens around what happened, so the evening's window isn't in view until everything is.
  await expect(box.getByRole('img', { name: /Outside every window/ })).toHaveCount(0);
  const parts = box.getByRole('img', { name: /^Weekdays.*Time limited/ });
  await expect(parts).toHaveCount(2);
  const color = (n: number) => parts.nth(n).evaluate((e) => getComputedStyle(e).backgroundColor);
  expect(await color(0)).toBe(await color(1));
  await box.getByRole('img', { name: /In the car/ }).hover();
  await expect(page.getByText('Applied because of: Can see Bluetooth “Car”')).toBeVisible();
  await expect(box.getByRole('img', { name: /Kids.*Applies always/ })).toBeVisible();

  // A click goes close to one app, and the table follows.
  await box.getByRole('button', { name: /Films/ }).click();
  await expect(rows).toHaveCount(1);
  await box.getByRole('button', { name: /Films/ }).hover();
  await expect(page.getByText('Counted: 20m 5s')).toBeVisible();
  await box.getByRole('button', { name: 'Show everything' }).click();
  await expect(rows).toHaveCount(2);
  await expect(box.getByRole('img', { name: /Outside every window/ })).toBeVisible();

  // The wheel zooms with Ctrl only, and dragging moves.
  const bar = (await box.getByRole('button', { name: /Drawing/ }).boundingBox())!;
  await page.mouse.move(bar.x, bar.y + 10);
  await page.mouse.wheel(0, -1);
  await expect(rows).toHaveCount(2);
  await page.keyboard.down('Control');
  for (let i = 0; i < 12; i++) await page.mouse.wheel(0, -200);
  await page.keyboard.up('Control');
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText('Drawing');
  const start = async () => (await box.getByRole('button', { name: /Drawing/ }).boundingBox())!.x;
  const x = await start();
  await page.mouse.down();
  await page.mouse.move(bar.x + 60, bar.y + 10, { steps: 5 });
  await page.mouse.up();
  await expect.poll(start).toBeCloseTo(x + 60, 0);
});
