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

test('schedule asks for an earning before it can be saved', async ({ app, page }) => {
  await app.create('/learning/earning', 'earning', 'Practice');
  await app.create('/groups/schedules', 'schedule', 'After school', async () => {
    await app.button('Add window').click();
    await page.getByLabel('End', { exact: true }).fill('00:00');
    await page.getByLabel('Can earn time with questions').check();
    await expect(app.dialog().getByRole('button', { name: 'Save', exact: true })).toBeDisabled();
    await app.pick('Earning', /.+/);
  });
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
  await page.getByLabel('Latitude').fill('43.7');
  await page.getByLabel('Longitude').fill('-79.4');
}));
test('hardware group', ({ app }) => app.create('/groups/hardware', 'hardware group', 'No camera', () => app.dialog().getByText('Block', { exact: true }).first().click()));
test('Wi-Fi group', ({ app, page }) => app.create('/groups/wifi', 'Wi-Fi group', 'Home networks', async () => {
  await app.button('Add network').click();
  await page.getByLabel('SSID').fill('home');
  await app.dialog().getByRole('textbox', { name: 'Password' }).fill('secret123');
}));
test('domain group', ({ app, page }) => app.create('/groups/domains', 'domain group', 'Video sites', async () => {
  await app.button('Add domain').click();
  await page.getByLabel('Domain', { exact: true }).fill('example.com');
}));
test('phone group', ({ app, page }) => app.create('/groups/phones', 'phone group', 'Grandparents', async () => {
  await app.button('Add number').click();
  await page.getByLabel('Number', { exact: true }).fill('4165550100');
}));
test('permission group', ({ app }) => app.create('/settings/users', 'permission group', 'Babysitters', () => app.button('Add rule').click()));

test('policy: every tab opens and links items', ({ app, page }) => app.create('/policies/child', 'policy', 'Everything', async () => {
  const dialog = app.dialog();
  for (const name of await dialog.getByRole('tab').allInnerTexts()) {
    await dialog.getByRole('tab', { name, exact: true }).click();
    const links = dialog.locator('input[placeholder="Link"]:visible');
    for (let i = 0; i < (await links.count()); i++) {
      await links.nth(i).click();
      const option = page.getByRole('option').filter({ visible: true, hasNotText: 'Create new' }).first();
      if (await option.isVisible()) await option.click();
      await page.keyboard.press('Escape').catch(() => {});
      await expect(dialog).toBeVisible();
    }
  }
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
  await expect(app.dialog().getByRole('textbox', { name: 'Name', exact: true })).toBeVisible();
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
