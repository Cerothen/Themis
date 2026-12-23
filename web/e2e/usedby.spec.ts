import { expect, test } from './app';

test('the number under "Used by" lists what uses an item, and opens it', async ({ app, page }) => {
  const group = await app.api('POST', '/software-groups', { name: 'Linked apps', os: 'android', packages: [] });
  const item = { kind: 'software', softwareGroupId: group.id, action: 'limit', limitMinutes: 30 };
  for (const name of ['First user', 'Second user']) await app.api('POST', '/policies', { name, kind: 'child', settings: {}, items: [item] });
  await page.goto('/groups/software');
  const row = page.getByRole('row', { name: /Linked apps/ });
  await row.getByRole('button', { name: /^Used by 2/ }).click();
  await expect(page.getByRole('heading', { name: 'Linked apps' }), 'the row itself does not open').toHaveCount(0);
  await expect(page.getByText('policies', { exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: 'First user' })).toBeVisible();
  await page.getByRole('button', { name: 'Second user' }).click();
  await expect(app.dialog().getByRole('heading', { name: 'Second user' })).toBeVisible();
});
