import { expect, test } from '@playwright/test';
import { Themis } from './app';

/** Some proxies answer "425 Too Early" while a connection opens; a page of those gets a visitor blocked. */
test('told "too early", the app waits a little, tries once and then goes on', async ({ page }) => {
  const app = new Themis(page);
  await app.signIn();
  const sent: { at: number; early: boolean }[] = [];
  let until = 0;
  await page.route('**/api/v1/**', async (route) => {
    const now = Date.now();
    until ||= now + 1_500;
    const early = now < until;
    sent.push({ at: now, early });
    await (early ? route.fulfill({ status: 425, body: '' }) : route.continue());
  });
  await page.goto('/devices');
  await expect(page.locator('tbody tr').first()).toBeVisible({ timeout: 15_000 });
  const early = sent.filter((s) => s.early);
  // What was on its way, then nothing for a second, then a single try.
  const last = early.filter((s) => s.at - early[0].at > 700);
  expect(early.length).toBeGreaterThan(0);
  expect(last.length).toBeLessThanOrEqual(1);
});
