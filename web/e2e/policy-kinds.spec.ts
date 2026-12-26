import { expect, test } from './app';

test('a setting that only device policies have is marked there and missing in child policies', async ({ app, page }) => {
  for (const kind of ['Device policy', 'Child policy']) {
    await page.goto('/policies');
    await app.button('New policy').first().click();
    const dialog = page.getByRole('dialog').last();
    if (kind === 'Device policy') {
      await dialog.getByRole('combobox', { name: 'Kind' }).click();
      await page.getByRole('option', { name: kind }).click();
    }
    await dialog.getByRole('tab', { name: 'Device', exact: true }).click();
    await expect(dialog.getByText('Children can change their own sign-in')).toBeVisible();
    await expect(dialog.getByText('With no child signed in')).toHaveCount(kind === 'Device policy' ? 1 : 0);
    await expect(dialog.getByRole('img', { name: /^Only in device policies/ })).toHaveCount(kind === 'Device policy' ? 1 : 0);
    if (kind === 'Device policy') await page.screenshot({ path: 'test-results/policy-kinds.png' });
  }
});

test('related tabs share a main tab, which shows their changes and remembers the open one', async ({ app, page }) => {
  await page.goto('/policies');
  await app.button('New policy').first().click();
  const dialog = app.dialog();
  const main = dialog.getByRole('tablist').first().getByRole('tab');
  await expect(main).toHaveText(['General', 'Triggers', 'Time and schedules', 'Apps', 'Web and calls', 'Device', 'Platforms']);
  await app.tab('Platforms');
  await app.tab('Windows');
  await expect(dialog.getByText('Block Task Manager for the child account')).toBeVisible();
  // It is about Windows, so it names no Android version.
  await expect(dialog.getByRole('tabpanel').last().getByText(/Android \d/)).toHaveCount(0);
  await dialog.getByText('Set', { exact: true }).first().click();
  await expect(main.last()).toHaveAttribute('data-state', 'changed');
  await app.tab('Apps');
  await app.tab('Platforms');
  await expect(dialog.getByRole('tab', { name: 'Windows' })).toHaveAttribute('aria-selected', 'true');

  // A device policy is for one system: its tab needs no group.
  await app.tab('General');
  await dialog.getByRole('combobox', { name: 'Kind' }).click();
  await page.getByRole('option', { name: 'Device policy' }).click();
  await expect(main.last()).toHaveText(/^Android/);
});

test('on a phone the names of settings have room', async ({ app, page }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto('/policies');
  await app.button('New policy').first().click();
  await app.tab('Platforms');
  const name = app.dialog().getByText('Back out of Settings screens that could remove the agent');
  const badge = app.dialog().getByText('Accessibility · Android 8.0+').first();
  const [a, b] = [(await name.boundingBox())!, (await badge.boundingBox())!];
  expect(a.width).toBeGreaterThan(180);
  expect(b.y).toBeGreaterThanOrEqual(a.y + a.height - 1);
  await page.screenshot({ path: 'test-results/policy-phone.png' });
});
