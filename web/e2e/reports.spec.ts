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

test('filters and pages of the report tables', async ({ app }) => {
  const { page } = app;
  const at = (n: number) => new Date(Date.now() - n * 60_000).toISOString();
  await page.route('**/api/v1/reports/learning*', (route) => route.fulfill({ json: {
    days: [], types: [],
    rounds: Array.from({ length: 60 }, (_, n) => ({
      id: `r${n}`, gameId: n % 2 ? 'counting' : 'spelling', grade: String(n % 3), playedAt: at(n), prompt: `Task ${n}`,
      passed: n % 5 !== 0, skipped: false, revoked: false, arcade: false, awardedSeconds: 60,
    })),
  } }));
  await page.goto('/reports/learning');
  const box = page.getByRole('group', { name: 'Rounds played' });
  const rows = box.locator('tbody tr');
  await expect(rows).toHaveCount(25);
  await expect(box.getByText('1–25 of 60')).toBeVisible();
  await expect(rows.first()).toContainText('Task 0'); // the newest
  await box.getByRole('button', { name: 'Next page' }).click();
  await expect(box.getByText('26–50 of 60')).toBeVisible();

  // A filter starts at the first page again.
  await box.getByRole('combobox', { name: 'Result' }).click();
  await page.getByRole('option', { name: 'Wrong' }).click();
  await expect(rows).toHaveCount(12);
  await box.getByRole('combobox', { name: 'Grade' }).click();
  await page.getByRole('option', { name: '0', exact: true }).click();
  await expect(rows).toHaveCount(4);
  await box.getByRole('button', { name: 'Clear all' }).click();

  await box.getByRole('combobox', { name: 'Rows per page' }).click();
  await page.getByRole('option', { name: '10', exact: true }).click();
  await expect(rows).toHaveCount(10);
  await page.reload();
  await expect(rows).toHaveCount(10);
});
