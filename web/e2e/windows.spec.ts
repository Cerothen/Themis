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

// Here and not beside the other software tests, because only one of them may have the computer open.
test('a computer always has the software of a group', async ({ app, page }) => {
  await app.api('POST', '/software-groups', { name: 'Always there', os: 'windows', packages: [{ packageName: 'always-there.exe' }] });
  const open = async () => {
    await page.goto('/devices/windows');
    await page.locator('tr', { hasText: 'Study computer' }).getByRole('button', { name: 'Edit' }).click();
    await app.tab('Apps');
  };
  await open();
  await app.dialog().getByRole('button', { name: 'Link', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Always there' }).click();
  await app.save();
  // It is listed though it isn't there.
  await open();
  await expect(app.dialog().getByRole('row', { name: /always-there\.exe/ })).toContainText(/Not (installed|known).*nothing to install it from/i);
  await app.dialog().getByRole('button', { name: 'Remove', exact: true }).click();
  await app.save();
  await page.goto('/settings/audit');
  await expect(page.getByRole('row', { name: /device\.software_set.*Study computer.*groups: Always there/ })).toBeVisible();
});

test('files start in a folder a computer has, and actions are those it can do', async ({ app, page }) => {
  await page.goto('/devices/windows');
  await page.locator('tr', { hasText: 'Study computer' }).getByRole('button', { name: 'Edit' }).click();
  await app.tab('Actions');
  await expect(app.button('Turn the screen off')).toBeVisible();
  await expect(app.button('Unlock the screen')).toHaveCount(0);
  await expect(app.button('Locate')).toHaveCount(0);
  await app.tab('Files');
  await app.button('Connect').click();
  const path = app.dialog().getByRole('textbox', { name: 'Folder', exact: true });
  await expect(path).toHaveValue('C:/Users');
  const device = (await app.api('GET', '/devices')).find((d: { name: string }) => d.name === 'Study computer');
  const asked = (await app.api('GET', `/devices/${device.id}/commands`)).filter((c: { kind: string }) => c.kind === 'file_list');
  expect(asked.map((c: { payload: unknown }) => c.payload)).toEqual([{ path: 'C:/Users' }]);
  await app.dialog().getByRole('button', { name: 'Up', exact: true }).click();
  await expect(path).toHaveValue('C:/');
  await app.dialog().getByRole('button', { name: 'Up', exact: true }).click();
  await expect(path).toHaveValue('/');
  for (const typed of ['C:/test/Testing', '/c:/test/Testing', 'c:\\test\\Testing']) {
    await path.fill(typed);
    await path.press('Enter');
    await expect(path).toHaveValue('C:/test/Testing');
  }
  await page.screenshot({ path: 'test-results/windows-files.png' });
  await path.fill('test');
  await expect(app.dialog().getByRole('button', { name: 'Open', exact: true })).toBeDisabled();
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
