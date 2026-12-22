import { expect, test } from './app';

test('accounts of a computer: no rules for a parent, a child for the other', async ({ app, page }) => {
  await page.goto('/devices');
  await page.getByRole('tab', { name: 'Windows' }).click();
  await page.locator('tr', { hasText: 'Study computer' }).getByRole('button', { name: 'Edit' }).click();
  await app.dialog().getByRole('tab', { name: 'Rules' }).click();
  const parent = page.getByTestId('user-S-1-5-21-1-2-3-1001'), kids = page.getByTestId('user-S-1-5-21-1-2-3-1002');
  await expect(parent.getByText('Administrator')).toBeVisible();
  await expect(parent.getByRole('switch', { name: 'No rules in this account' })).toBeChecked();
  await expect(parent.getByRole('combobox')).toHaveCount(0);
  await expect(parent.getByRole('button', { name: 'Remove user' })).toHaveCount(0);
  await parent.locator('label', { hasText: 'No rules in this account' }).click();
  await expect(parent.getByText('An administrator can remove any program')).toBeVisible();
  await parent.locator('label', { hasText: 'No rules in this account' }).click();
  await kids.getByRole('combobox', { name: 'Child' }).click();
  await page.getByRole('option', { name: 'Sam' }).click();
  await page.screenshot({ path: 'test-results/windows-accounts.png' });
  await app.save();
  const device = (await app.api('GET', '/devices')).find((d: { name: string }) => d.name === 'Study computer');
  const { users } = await app.api('GET', `/devices/${device.id}/assignment`);
  expect(users.sort((a: { key: string }, b: { key: string }) => a.key.localeCompare(b.key)).map((u: { exempt?: boolean; childId?: string }) => [!!u.exempt, !!u.childId])).toEqual([[true, false], [false, true]]);
});

test.describe('adding a computer', () => {
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the fixture names from the pattern
  test.use({ allow: async ({}, use) => { await use([/^401 GET \/api\/v1\/me$/, /^404 POST \/api\/v1\/enrollments\/app$/]); } });
  test('steps, the installer and a code to type', async ({ app, page }) => {
    await page.goto('/devices');
    await app.button('Add device').click();
    await app.dialog().getByRole('tab', { name: 'Windows' }).click();
    await expect(page.getByText('More info, then Run anyway')).toBeVisible();
    await app.button('Download installer').click();
    await expect(page.getByText('No Windows app has been uploaded')).toBeVisible();
    await app.button('Install with a typed code').click();
    await app.button('Create a code').click();
    await expect(page.getByText(/^app-setup\.exe install -server http\S+ -code \S+ -ca [0-9a-f]{64} -quiet$/)).toBeVisible();
    await page.screenshot({ path: 'test-results/windows-add.png' });
  });
});
