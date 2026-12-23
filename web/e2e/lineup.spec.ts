import type { Page } from '@playwright/test';
import { expect, test } from './app';

/** Fields side by side whose boxes don't start at the same height. */
const crooked = (page: Page) => page.evaluate(() => {
  const boxes = [...document.querySelectorAll<HTMLElement>('.mantine-InputWrapper-root')].filter((w) => w.offsetParent && w.querySelector('.mantine-InputWrapper-label'))
    .map((w) => ({ w, box: w.querySelector<HTMLElement>('.mantine-Input-wrapper') })).filter((x) => x.box);
  const out: string[] = [];
  for (const a of boxes) for (const b of boxes) {
    if (a === b || a.w.parentElement !== b.w.parentElement) continue;
    const [x, y] = [a.w.getBoundingClientRect(), b.w.getBoundingClientRect()];
    if (x.right > y.left || Math.abs(x.top - y.top) > 40) continue;
    const off = a.box!.getBoundingClientRect().top - b.box!.getBoundingClientRect().top;
    if (Math.abs(off) > 1.5) out.push(`${a.w.innerText.split('\n')[0]} / ${b.w.innerText.split('\n')[0]}: ${off.toFixed(1)}`);
  }
  for (const row of document.querySelectorAll('.kt-row')) {
    const box = row.querySelector<HTMLElement>(':scope > .mantine-InputWrapper-root .mantine-Input-wrapper');
    for (const b of row.querySelectorAll<HTMLElement>(':scope > .mantine-Button-root')) {
      if (!box?.offsetParent || Math.abs(b.getBoundingClientRect().top - box.getBoundingClientRect().top) <= 1.5 || b.getBoundingClientRect().top > box.getBoundingClientRect().bottom) continue;
      out.push(`button ${b.innerText}: ${(b.getBoundingClientRect().top - box.getBoundingClientRect().top).toFixed(1)}`);
    }
  }
  return out;
});

test('fields in a row line up on every settings page', async ({ app, page }) => {
  expect(app).toBeTruthy(); // signed in
  for (const at of ['server', 'branding', 'updates', 'users', 'sign-in', 'notifications', 'agents']) {
    await page.goto(`/settings/${at}`);
    await expect(page.getByRole('tabpanel').locator('button, table').first(), at).toBeVisible({ timeout: 15_000 });
    await page.waitForTimeout(300);
    expect(await crooked(page), at).toEqual([]);
    if (at === 'server') await page.screenshot({ path: 'test-results/lineup.png', fullPage: true });
  }
});

test('and in the editors', async ({ app, page }) => {
  for (const [at, name] of [['children', 'New child'], ['policies', 'New policy'], ['groups', 'New software group'], ['groups/schedules', 'New schedule'], ['groups/phones', 'New phone group'], ['groups/wifi', 'New Wi-Fi network group'], ['groups/places', 'New place'], ['learning/earning', 'New earning setup']]) {
    await page.goto(`/${at}`);
    await page.getByRole('tabpanel').getByRole('button', { name: /^New/ }).first().click();
    for (const tab of await app.dialog().getByRole('tab').all()) {
      await tab.click();
      const add = app.dialog().getByRole('button', { name: /^Add/ }).first();
      if (await add.isVisible() && await add.isEnabled()) await add.click();
      await page.waitForTimeout(150);
      expect(await crooked(page), `${name}: ${await tab.innerText()}`).toEqual([]);
      if (at === 'groups/schedules') await page.screenshot({ path: 'test-results/lineup-schedule.png' });
      await page.keyboard.press('Escape');
      if (!(await app.dialog().isVisible())) break;
    }
  }
});
