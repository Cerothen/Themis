import { expect, test } from './app';

test('the home screen tab shows what the child sees and keeps what is set', async ({ app, page }) => {
  const group = await app.api('POST', '/software-groups', { name: 'Home screen apps', os: 'android', packages: [{ packageName: 'org.example.chalk' }, { packageName: 'org.example.maze' }] });
  const always = await app.api('POST', '/software-groups', { name: 'Home screen tools', os: 'android', packages: [{ packageName: 'org.example.sums' }] });
  const items = [{ kind: 'software', softwareGroupId: always.id, action: 'allow', limitMinutes: 0 }, { kind: 'software', softwareGroupId: group.id, action: 'schedule', limitMinutes: 0 }];
  await app.api('POST', '/policies', { name: 'Home screen policy', kind: 'child', settings: {}, items });
  const open = async () => {
    await page.goto('/policies');
    await page.locator('tr', { hasText: 'Home screen policy' }).getByRole('button', { name: /^(Edit|Open)/ }).first().click();
    await app.tab('Apps');
    await app.tab('Home screen');
  };
  await open();
  const preview = app.dialog().getByTestId('home-preview');
  await expect(preview.getByRole('listitem')).toHaveCount(3);
  await app.dialog().getByText('No time left').click();
  await expect(preview.getByRole('img', { name: 'Closed for now' })).toHaveCount(2);
  await page.screenshot({ path: 'test-results/home-screen.png' });

  // Unset by itself, and it says what applies then; once set, the choices are offered.
  await expect(app.dialog().getByText(/Free choice/).first()).toBeVisible();
  const row = (name: string) => app.dialog().getByRole('group').or(app.dialog().locator('.mantine-Stack-root')).filter({ has: page.getByText(name, { exact: true }) }).last();
  await row('Which home screen').getByText('Set', { exact: true }).click();
  await app.pick('Which home screen', 'Always this app');
  await row('Apps that are closed for now').getByText('Set', { exact: true }).click();
  await app.pick('Apps that are closed for now', 'Hide');
  await expect(preview.getByRole('listitem')).toHaveCount(1);
  await row('Home screen while the rules are paused').getByText('Set', { exact: true }).click();
  const other = app.dialog().getByLabel('Home screen while the rules are paused');
  await other.fill('not an app');
  await app.dialog().getByRole('button', { name: 'Save', exact: true }).click();
  await expect(app.dialog().getByText(/^Enter a package name/).first()).toBeVisible();
  await other.fill('org.example.launcher');

  // Adding an app means adding it to one of the groups.
  await app.button('Add an app').click();
  await page.getByRole('menuitem', { name: 'Home screen tools' }).click();
  await expect(page.getByRole('heading', { name: 'Home screen tools' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('heading', { name: 'Home screen tools' })).toHaveCount(0);
  await app.save();
  await open();
  await expect(app.dialog().getByRole('combobox', { name: 'Which home screen' })).toHaveValue('Always this app');
  await expect(app.dialog().getByLabel('Home screen while the rules are paused')).toHaveValue('org.example.launcher');
});
