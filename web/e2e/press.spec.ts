import { expect, test } from './app';

/** A real finger on a phone: the browser makes its own long press, selection and mouse events of it. */
test.use({ viewport: { width: 390, height: 780 }, hasTouch: true, isMobile: true });

test('what a long press shows stays, and no text is selected', async ({ app, page }) => {
  const name = 'Every single app that has anything to do with drawing, painting and colouring in for a rainy day';
  await app.api('POST', '/software-groups', { name, os: 'android', packages: [] });
  const cdp = await page.context().newCDPSession(page);
  const press = async (box: { x: number; y: number; width: number; height: number } | null, ms: number) => {
    const at = { x: box!.x + box!.width / 2, y: box!.y + box!.height / 2 };
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [at] });
    await page.waitForTimeout(ms);
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  };
  const selected = () => page.evaluate(() => String(getSelection()));

  await page.goto('/devices');
  const badge = page.getByText(/^(Awake|Asleep|Quiet|New)$/).first();
  await badge.waitFor();
  await press(await badge.boundingBox(), 1000);
  const tip = page.getByRole('tooltip');
  await page.waitForTimeout(1500);
  await expect(tip).toBeVisible();
  expect(await selected()).toBe('');
  await press({ x: 5, y: 700, width: 1, height: 1 }, 50);
  await expect(tip).toHaveCount(0);

  await page.goto('/groups/software');
  await page.getByText(name).first().click();
  await app.dialog().waitFor();
  const title = app.dialog().getByRole('heading', { name }).first();
  const full = page.getByTestId('full-text');
  await page.waitForTimeout(400);
  await press(await title.boundingBox(), 1000);
  await page.waitForTimeout(1500);
  await expect(full).toHaveText(name);
  expect(await selected()).toBe('');
  await page.waitForTimeout(6500);
  await expect(full, 'after 8 seconds').toBeVisible();
  await expect(full, 'after 10 seconds').toHaveCount(0, { timeout: 4000 });
  await press(await title.boundingBox(), 1000);
  await expect(full).toBeVisible();
  await press(await app.dialog().getByRole('tab').first().boundingBox(), 50);
  await expect(full).toHaveCount(0);
});
