import { expect, test } from './app';

/** The Devices list says of each device whether it is in touch. */
test('the list of devices has a badge for the state of each', async ({ app, page }) => {
  let state = 'awake';
  await page.route('**/api/v1/live', async (route) => {
    const r = await route.fetch();
    const d = (await r.json()) as { devices: object[] };
    await route.fulfill({ response: r, json: { ...d, devices: d.devices.map((x) => ({ ...x, state })) } });
  });
  await page.goto('/devices');
  await expect(app.button('Account')).toBeVisible();
  const row = page.locator('tbody tr').first();
  await expect(page.getByRole('columnheader', { name: 'Status' })).toBeVisible();
  await expect(row.getByText('Awake', { exact: true })).toBeVisible();
  state = 'missing';
  await page.reload();
  await row.getByText('Missing', { exact: true }).hover();
  await expect(page.getByText('for more than a day')).toBeVisible();
  await page.screenshot({ path: 'test-results/device-state.png' });
});
