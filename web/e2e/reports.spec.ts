import { expect, test } from './app';

test('usage of several children, with and without the system', async ({ app }) => {
  const { page } = app;
  await page.goto('/reports/usage');
  const apps = page.locator('table').nth(1);
  const total = apps.locator('tfoot');
  await expect(apps.getByText('org.example.video').first()).toBeVisible();
  await expect(apps.getByText('Home screen')).toHaveCount(0);
  await expect(total).toContainText('100%');
  const one = await total.innerText();

  await page.getByRole('switch', { name: 'Show system' }).click({ force: true });
  await expect(apps.getByText('Home screen')).toBeVisible();
  await expect(total).not.toHaveText(one);
  await expect(total).toContainText('100%');
  await page.getByRole('switch', { name: 'Show system' }).click({ force: true });
  await expect(apps.getByText('Home screen')).toHaveCount(0);

  // The names already chosen cover the field's own input.
  await page.getByRole('combobox', { name: 'Children' }).press('ArrowDown');
  await page.getByRole('option', { name: 'Sam' }).click();
  await expect.poll(() => total.innerText()).not.toBe(one);
});
