import { expect, test } from './app';

test('user accounts of a device: a child and an app list for each', async ({ app, page }) => {
  await app.api('POST', '/software-groups', { name: 'Homework apps', os: 'android', packages: [{ packageName: 'org.example.draw' }] });
  await page.goto('/devices');
  await page.locator('tr', { hasText: 'Kitchen tablet' }).getByRole('button', { name: 'Edit' }).click();
  await app.dialog().getByRole('tab', { name: 'Rules' }).click();
  const account = page.getByTestId('user-10');
  await expect(account.getByText('Homework', { exact: true })).toBeVisible();
  await expect(page.getByTestId('user-0').getByText('Main user')).toBeVisible();
  await expect(page.getByTestId('user-11').getByText('Not controlled')).toBeVisible();
  await account.getByRole('combobox', { name: 'Child' }).click();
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
