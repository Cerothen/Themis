import { expect, test } from './app';

test('user accounts of a device: a child and an app list for each', async ({ app, page }) => {
  await app.api('POST', '/software-groups', { name: 'Homework apps', os: 'android', packages: [{ packageName: 'org.example.draw' }] });
  await page.goto('/devices');
  await expect(page.locator('tr', { hasText: 'Kitchen tablet' })).toHaveCount(1);
  await page.locator('tr', { hasText: 'Kitchen tablet' }).getByRole('button', { name: 'Edit' }).click();
  // One device: nobody picks a user, and with the main one on the screen there is nothing to switch.
  await expect(page.getByTestId('active-user')).toHaveText('The main user is on the screen.');
  await expect(app.dialog().getByRole('combobox', { name: 'User account' })).toHaveCount(0);
  await app.dialog().getByRole('tab', { name: 'Rules' }).click();
  const account = page.getByTestId('user-10');
  await expect(account.getByText('Homework', { exact: true })).toBeVisible();
  await expect(page.getByTestId('user-0').getByText('Main user')).toBeVisible();
  await expect(page.getByTestId('user-11').getByText('Not controlled')).toBeVisible();
  // A test beside this one may have the same tablet open.
  const child = account.getByRole('combobox', { name: 'Child' });
  await expect(child.and(page.locator(':enabled')).or(app.button('Take over')).first()).toBeVisible();
  if (await app.button('Take over').isVisible()) await app.button('Take over').click();
  await child.click();
  await page.getByRole('option', { name: 'Sam' }).click();
  await account.getByRole('combobox', { name: 'Only allow the apps of' }).click();
  await page.getByRole('option', { name: 'Homework apps' }).click();
  await page.getByLabel('New user').fill('Guest');
  await app.button('Add user').click();
  await expect(page.getByText('Waiting until the device connects')).toBeVisible();
  await app.save();
  const device = (await app.api('GET', '/devices')).find((d: { name: string }) => d.name === 'Kitchen tablet');
  const { users } = await app.api('GET', `/devices/${device.id}/assignment`);
  const saved = users.find((u: { key: string }) => u.key === '10');
  expect(saved.childId).toBeTruthy();
  expect(saved.softwareGroupId).toBeTruthy();
});

test.describe('another user on the screen', () => {
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the fixture names from the pattern
  test.use({ allow: async ({}, use) => { await use([/^401 GET \/api\/v1\/me$/, /^409 POST \/api\/v1\/locks$/, /^409 POST \/api\/v1\/devices\/[^/]+\/commands$/]); } });
  test('is named, and can make way for the main user', async ({ app, page }) => {
    const sent: { kind: string }[] = [];
    await page.route('**/api/v1/devices/*/status', async (route) => {
      const r = await route.fetch();
      const d = await r.json();
      await route.fulfill({ response: r, json: { ...d, inUse: { deviceId: 'other', name: 'Homework', main: false } } });
    });
    await page.route('**/api/v1/devices/*/commands', async (route) => {
      if (route.request().method() !== 'POST') return route.continue();
      const body = route.request().postDataJSON();
      sent.push(body);
      if (body.kind === 'lock') return route.fulfill({ status: 409, contentType: 'application/problem+json', json: { status: 409, title: 'Conflict', detail: 'switch_user' } });
      return route.fulfill({ status: 201, json: { id: 'x', deviceId: 'x', kind: body.kind, payload: {}, createdBy: '', createdAt: new Date().toISOString(), status: 'delivered', result: {} } });
    });
    await page.goto('/devices');
    await page.locator('tr', { hasText: 'Kitchen tablet' }).getByRole('button', { name: 'Edit' }).click();
    await expect(page.getByTestId('active-user')).toContainText('Homework is on the screen');
    await app.tab('Actions');
    await app.button('Turn the screen off').click();
    await expect(page.getByText('does not allow this. Switch the device to the main user')).toBeVisible();
    await app.tab('Apps');
    await expect(page.getByTestId('active-user')).toContainText('Homework');
    await page.screenshot({ path: 'test-results/active-user.png' });
    await app.button('Switch to the main user').click();
    await expect.poll(() => sent.map((c) => c.kind)).toEqual(['lock', 'switch_user']);
  });
});
