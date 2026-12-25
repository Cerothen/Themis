import { expect, test, Themis } from './app';

test('a permission group is one table, and applies to its own children and devices only', async ({ app, page, browser }) => {
  await page.goto('/settings/users');
  await app.button('New permission group').click();
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).first().fill('Aunts');
  await app.tab('Permissions');
  const choose = (what: string, value: string) => app.dialog().getByRole('radiogroup', { name: what, exact: true }).getByText(value, { exact: true }).click();
  const row = (name: string) => app.dialog().locator('tr', { hasText: name });
  await expect(row('Erase devices')).toContainText('Devices');
  await expect(row('Manage users and permission groups')).toContainText('Whole server');
  await choose('All of “Devices”', 'Allow');
  await choose('Erase devices', 'Deny');
  await choose('Open a terminal on devices', 'Unset');
  await choose('View children, their time and activity', 'Allow');
  await page.screenshot({ path: 'test-results/permission-group.png' });
  await app.tab('Children and devices');
  const link = async (list: string, item: string) => {
    await app.dialog().getByRole('group', { name: list, exact: true }).getByRole('button', { name: 'Link', exact: true }).click();
    await page.getByRole('menuitem', { name: item }).click();
  };
  await link('Children', 'Alex');
  await link('Devices', 'Kitchen tablet');
  await page.screenshot({ path: 'test-results/permission-group-links.png' });
  await app.save();

  const group = (await app.api('GET', '/groups')).find((g: { name: string }) => g.name === 'Aunts');
  const effect = (id: string) => group.rules.find((r: { permission: string }) => r.permission === id)?.effect;
  expect([effect('devices.view'), effect('devices.erase'), effect('devices.terminal'), effect('children.view')]).toEqual(['allow', 'deny', undefined, 'allow']);

  // A second group lets the same person look at the computer, and no more.
  const computer = (await app.api('GET', '/devices')).find((d: { name: string }) => d.name === 'Study computer');
  const look = await app.api('POST', '/groups', { name: 'Look', idpClaim: '', rules: [{ permission: 'devices.view', effect: 'allow' }], children: [], devices: [{ deviceId: computer.id }] });
  await app.api('POST', '/users/builtin', { username: 'aunt', name: 'Aunt', email: '', password: 'demo-demo-demo', isAdmin: false, groups: [group.id, look.id] });
  const theirs = await (await browser.newContext()).newPage();
  const bad: string[] = [];
  theirs.on('response', (r) => { if (r.status() === 403 || r.status() === 404) bad.push(`${r.request().method()} ${r.url()}`); });
  const aunt = new Themis(theirs);
  await aunt.signIn('aunt');
  await theirs.goto('/children');
  await expect(theirs.getByText('Alex', { exact: true })).toBeVisible();
  await expect(theirs.getByText('Sam', { exact: true })).toHaveCount(0);
  await theirs.goto('/devices');
  const open = (name: string) => theirs.locator('tr', { hasText: name }).getByRole('button', { name: 'Edit' }).click();
  await open('Kitchen tablet');
  await aunt.tab('Actions');
  await expect(aunt.button('Turn the screen off')).toBeVisible();
  await expect(aunt.dialog().getByRole('tab', { name: 'Terminal' })).toHaveCount(0);
  await theirs.goto('/devices');
  await theirs.getByRole('tab', { name: 'Windows' }).click();
  await open('Study computer');
  await aunt.tab('Actions');
  await expect(aunt.button('Turn the screen off')).toHaveCount(0);
  await expect(aunt.dialog().getByRole('tab', { name: 'Files' })).toHaveCount(0);
  await expect(aunt.dialog().getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
  await theirs.screenshot({ path: 'test-results/permission-group-aunt.png' });
  expect(bad).toEqual([]);
  await theirs.context().close();
});
