import { expect, test } from './app';

test('a policy names programs that are never suspended', async ({ app, page }) => {
  await app.create('/policies', 'policy', 'Still games', async () => {
    await app.tab('Platforms');
    await app.tab('Windows');
    const dialog = app.dialog();
    const name = 'Never suspend these programs';
    const field = dialog.locator('.mantine-Stack-root').filter({ hasText: name }).filter({ has: page.getByText('Set', { exact: true }) }).last();
    await field.getByText('Set', { exact: true }).click();
    const input = dialog.getByRole('textbox', { name }).or(dialog.getByRole('combobox', { name })).first();
    await input.fill('C:\\Games\\*.exe');
    await dialog.getByRole('button', { name: 'Add app' }).click();
    await expect(input).toHaveAttribute('aria-invalid', 'true');
    for (const id of ['C:\\Games\\Tanks Two\\*', 'other.exe']) {
      await input.fill(id);
      await dialog.getByRole('button', { name: 'Add app' }).click();
      await expect(input).toHaveValue('');
    }
    await dialog.getByRole('button', { name: 'Remove: other.exe' }).click();
    await input.scrollIntoViewIfNeeded();
    await page.screenshot({ path: 'test-results/suspend.png' });
  });
  await page.getByText('Still games', { exact: true }).first().click();
  await app.tab('Platforms');
  await app.tab('Windows');
  await expect(app.dialog().getByText('C:\\Games\\Tanks Two\\*', { exact: true })).toBeVisible();
  await expect(app.dialog().getByText('other.exe', { exact: true })).toHaveCount(0);
});
