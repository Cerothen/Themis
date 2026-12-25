import { readFileSync } from 'node:fs';
import { expect, test } from './app';

/** Every kind of item can be made in its editor. */
test('holiday', async ({ app, page }) => {
  await app.create('/groups/holidays', 'holiday', 'Winter break', async () => {
    await page.getByLabel('Start date').fill('2026-12-24');
    await page.getByLabel('End date').fill('2026-12-26');
    await app.pick('Behavior', 'Same as a weekday');
    await app.pick('Weekday', 'Sat');
  });
});

test('schedule: errors say what is missing, on the tab and at the field', async ({ app, page }) => {
  await page.goto('/groups/schedules');
  await app.button('New schedule').click();
  await app.tab('Windows');
  await app.button('Add window').click();
  const tab = app.dialog().getByRole('tab', { name: 'Windows' });
  await expect(tab).toHaveAttribute('data-state', 'changed');
  await page.getByLabel('End', { exact: true }).fill('00:00');
  await page.getByLabel('Can earn time with questions').check();
  await app.dialog().getByRole('button', { name: 'Save', exact: true }).click();
  await expect(app.dialog().getByRole('tab', { name: 'General' })).toHaveAttribute('data-state', 'error');
  await expect(tab).toHaveAttribute('data-state', 'error');
  await app.tab('General');
  await expect(app.dialog().getByText('Give it a name.')).toBeVisible();
  await expect(page.getByRole('alert').getByText(/^Row 1: Choose which questions/)).toBeVisible();
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).fill('After school');
  await app.tab('Windows');
  await expect(app.dialog().getByText(/^Choose which questions/)).toBeVisible();

  // An earning and a holiday can be made without leaving the schedule.
  await app.dialog().getByRole('button', { name: 'New', exact: true }).click();
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).fill('Made on the way');
  await app.dialog().getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('combobox', { name: 'Earning' })).toHaveValue('Made on the way');
  await expect(tab).toHaveAttribute('data-state', 'changed');
  await app.tab('Holidays');
  await app.dialog().getByRole('button', { name: 'Link', exact: true }).click();
  await page.getByRole('menuitem', { name: 'Create new' }).click();
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).fill('March break');
  await page.getByLabel('Start date').fill('2027-03-15');
  await page.getByLabel('End date').fill('2027-03-19');
  await app.dialog().getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'After school' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'March break' })).toHaveCount(0); // its window fades out first
  await expect(app.dialog().getByText('March break')).toBeVisible();
  await app.save();
  await expect(page.getByText('After school', { exact: true }).first()).toBeVisible();
});

test.describe('limit', () => {
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the fixture names from the pattern
  test.use({ allow: async ({}, use) => { await use([/^401 GET \/api\/v1\/me$/, /^422 PUT \/api\/v1\/policies/]); } });

  test('a limit without minutes is explained, and changing the mind clears it', async ({ app }) => {
    const group = await app.api('POST', '/software-groups', { name: 'Limit me', os: 'android', packages: [{ packageName: 'a.b' }] });
    const made = await app.api('POST', '/policies', { name: 'Limits', kind: 'child', settings: {}, items: [{ kind: 'software', softwareGroupId: group.id, action: 'limit', limitMinutes: 30 }] });
    expect(made).toHaveProperty('id');
    await app.api('POST', '/locks', { kind: 'policy', id: made.id });
    const back = await app.api('PUT', `/policies/${made.id}`, { ...made, items: [{ kind: 'software', softwareGroupId: group.id, action: 'limit', limitMinutes: 0 }] });
    expect(JSON.stringify(back)).toContain('body.items[0].limitMinutes');
    // Allowing it instead leaves the old minutes behind, which is no reason to refuse.
    const allowed = await app.api('PUT', `/policies/${made.id}`, { ...made, items: [{ kind: 'software', softwareGroupId: group.id, action: 'allow', limitMinutes: 30 }] });
    expect(allowed.items[0]).toMatchObject({ action: 'allow' });
  });
});

test('default policies always have a value and stay', async ({ app, page }) => {
  await page.goto('/policies/defaults');
  await expect(page.locator('tbody tr').first()).toBeVisible();
  await expect(app.button(/^New/)).toHaveCount(0);
  await expect(page.locator('tbody').getByRole('checkbox')).toHaveCount(0);
  await page.locator('tbody tr').first().getByRole('button', { name: 'Edit' }).click();
  for (const tab of await app.dialog().getByRole('tab').all()) {
    await tab.click();
    await expect(app.dialog().getByText('Unset', { exact: true })).toHaveCount(0);
  }
});

test('software group: known software is found by name', async ({ app, page }) => {
  const one = { package: 'com.mojang.minecraftpe', label: 'Block Builder' };
  await page.route('**/api/v1/apps?os=android', (r) => r.fulfill({ json: [one, { package: 'com.other', label: 'Other' }] }));
  await page.goto('/groups/software');
  await app.button('New software group').click();
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).fill('Found');
  await app.tab('Apps');
  const field = page.getByPlaceholder('Name or package');
  // By name or by id; a picked one goes into the list at once.
  await field.fill('mojang');
  await page.getByRole('option', { name: one.label }).click();
  await expect(field).toHaveValue('');
  const row = (name: string | RegExp) => app.dialog().getByRole('row', { name });
  await expect(row(one.label)).toContainText(one.package);
  await field.fill('block');
  await expect(page.getByRole('option')).toHaveCount(0);
  // Anything else is typed, and has to be an id.
  await field.fill('nothing like it');
  await field.press('Enter');
  await expect(app.dialog().getByRole('row')).toHaveCount(2);
  await field.fill('app.my.own');
  await field.press('Enter');
  await expect(field).toHaveValue('');
  await field.fill('com.other');
  await app.button('Add app').click();
  await expect(app.dialog().locator('tbody tr')).toContainText(['app.my.own', one.label, 'Other']);
  await row(/app\.my\.own/).getByRole('button', { name: 'Remove' }).click();
  await expect(app.dialog().locator('tbody tr')).toHaveCount(2);
  await app.save();
});

const simple: [string, string, string][] = [
  ['/groups/software', 'software group', 'Art apps'],
  ['/learning/gameGroups', 'game group', 'Number games'],
  ['/learning/earning', 'earning', 'Weekend earning'],
  ['/children/children', 'child', 'Robin'],
  ['/children/chores', 'chore', 'Water the plants'],
];
for (const [path, what, name] of simple) test(what, ({ app }) => app.create(path, what, name));

test('place', ({ app, page }) => app.create('/groups/places', 'place', 'Library', async () => {
  await app.tab('Location');
  await page.getByLabel('Latitude').fill('43.7');
  await page.getByLabel('Longitude').fill('-79.4');
}));
test('hardware group', ({ app }) => app.create('/groups/hardware', 'hardware group', 'No camera', async () => {
  await app.tab('Features');
  await app.dialog().getByText('Block', { exact: true }).first().click();
}));
test('Wi-Fi group', ({ app, page }) => app.create('/groups/wifi', 'Wi-Fi group', 'Home networks', async () => {
  await app.tab('Networks');
  await app.button('Add network').click();
  await page.getByLabel('SSID').fill('home');
  await app.dialog().getByRole('textbox', { name: 'Password' }).fill('secret123');
}));
test('domain group', ({ app, page }) => app.create('/groups/domains', 'domain group', 'Video sites', async () => {
  await app.tab('Domains');
  await app.button('Add domain').click();
  await page.getByLabel('Domain', { exact: true }).fill('example.com');
}));
test('phone group', ({ app, page }) => app.create('/groups/phones', 'phone group', 'Grandparents', async () => {
  await app.tab('Numbers');
  await app.button('Add number').click();
  await page.getByLabel('Number', { exact: true }).fill('4165550100');
}));
test('permission group', ({ app }) => app.create('/settings/users', 'permission group', 'Babysitters', async () => {
  await app.tab('Permissions');
  await app.dialog().getByText('Allow', { exact: true }).last().click();
}));

test('policy: every tab opens and links items', ({ app, page }) => app.create('/policies/child', 'policy', 'Everything', async () => {
  const dialog = app.dialog();
  let linked = 0;
  for (const name of await dialog.getByRole('tab').allInnerTexts()) {
    await dialog.getByRole('tab', { name, exact: true }).click();
    const links = dialog.getByRole('button', { name: 'Link', exact: true });
    for (let i = 0; i < (await links.count()); i++) {
      await links.nth(i).click();
      const items = page.getByRole('menuitem');
      await expect(items.first()).toBeVisible();
      const item = items.filter({ hasNotText: 'Create new' }).first();
      if (await item.count()) {
        await item.click();
        linked++;
      } else await page.keyboard.press('Escape');
      await expect(items).toHaveCount(0);
      await expect(dialog).toBeVisible();
    }
  }
  expect(linked).toBeGreaterThan(1);
  await dialog.getByRole('tab', { name: 'General' }).click();
}));

test('unsaved changes are kept unless the person throws them away', async ({ app, page }) => {
  await page.goto('/groups/schedules');
  await app.button('New schedule').click();
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).fill('x');
  await page.keyboard.press('Escape');
  const ask = page.getByRole('dialog', { name: 'Discard changes?' });
  await ask.getByRole('button', { name: 'Cancel' }).click();
  await expect(ask).toHaveCount(0);
  await page.goBack();
  await ask.getByRole('button', { name: 'Discard changes' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('a policy from a template, exported and imported again', async ({ app, page }) => {
  await page.goto('/policies/child');
  await app.button('Import or use a template').click();
  await app.button('Use this').first().click();
  await expect(page.getByText('was created')).toBeVisible();
  await app.button('Open the policy').click();
  await expect(app.dialog().getByRole('tab', { name: 'General' })).toBeVisible();
  await page.goto('/policies/child');
  await page.locator('tbody tr').first().getByRole('button').last().click();
  const saving = page.waitForEvent('download');
  await page.getByRole('menuitem', { name: 'Export' }).click();
  const file = await (await saving).path();
  await app.button('Import or use a template').click();
  await page.locator('input[type=file]').setInputFiles({ name: 'policy.yaml', mimeType: 'text/yaml', buffer: readFileSync(file) });
  await expect(page.getByText('was created')).toBeVisible();
});

test('two windows: the second sees who edits', async ({ app, page, context }) => {
  await app.create('/groups/domains', 'domain group', 'Locked list');
  const other = await context.newPage();
  await other.goto('/groups/domains');
  await other.locator('tr', { hasText: 'Locked list' }).getByRole('button', { name: 'Edit' }).click();
  await expect(other.getByRole('dialog')).toBeVisible();
  await page.goto('/groups/domains');
  await expect(page.getByText('Being edited by').first()).toBeVisible();
});
