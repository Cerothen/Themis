import { expect, test } from './app';

test('text that is cut off shows in full under the mouse and on a long press', async ({ app, page }) => {
  const name = 'Every single app that has anything to do with drawing, painting and colouring in for a rainy day';
  await app.api('POST', '/software-groups', { name, os: 'android', packages: [] });
  await page.setViewportSize({ width: 700, height: 900 });
  await page.goto('/groups/software');
  await page.getByText(name).first().click();
  await app.dialog().waitFor();
  const title = app.dialog().getByRole('heading', { name }).first();
  const full = page.getByTestId('full-text');
  await title.hover();
  await expect(full).toHaveText(name);
  await page.mouse.move(5, 5);
  await expect(full).toHaveCount(0);

  const touch = { pointerType: 'touch', clientX: 100, clientY: 100 };
  await title.dispatchEvent('pointerdown', touch);
  await title.dispatchEvent('pointerup', touch);
  await page.waitForTimeout(700);
  await expect(full, 'a tap shows nothing').toHaveCount(0);
  await title.dispatchEvent('pointerdown', touch);
  await expect(full).toHaveText(name);
  await title.dispatchEvent('pointerup', touch);
  await expect(full, 'it stays to be read').toBeVisible();
  await title.dispatchEvent('pointerdown', touch);
  await expect(full).toHaveCount(0);
  // Text that fits needs none.
  await app.dialog().getByRole('tab', { name: 'General' }).hover();
  await page.waitForTimeout(500);
  await expect(full).toHaveCount(0);
});
