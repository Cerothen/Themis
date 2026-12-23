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
