import type { Locator, Page } from '@playwright/test';
import { expect, test } from './app';

/** Every page and tab opens without an error, on a computer and on a phone. */
const pages = ['dashboard', 'children', 'devices', 'policies', 'groups', 'learning', 'reports', 'settings'];
for (const [size, viewport] of Object.entries({ computer: { width: 1280, height: 900 }, phone: { width: 390, height: 844 } })) {
  test(`all pages on a ${size}`, async ({ app, page }) => {
    test.setTimeout(90_000);
    await page.setViewportSize(viewport);
    for (const p of pages) {
      await page.goto(`/${p}`);
      await expect(page.getByRole('heading').first()).toBeVisible();
      const tabs = page.getByRole('main').getByRole('tab');
      for (let i = 0; i < (await tabs.count()); i++) {
        await tabs.nth(i).click();
        await page.waitForLoadState('networkidle');
      }
      const wide = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
      expect(wide, `${p} is wider than the ${size}`).toBeLessThanOrEqual(0);
    }
    expect(app.page).toBe(page);
  });
}

test('time added on the dashboard', async ({ app }) => {
  const { page } = app;
  await expect(page.getByText('Right now')).toBeVisible();
  await page.getByRole('main').getByRole('button', { name: /^\+/ }).last().click();
  await expect(page.getByText('Saved').first()).toBeVisible();
});

test('search finds pages and opens them', async ({ app, page }) => {
  await page.keyboard.press('Control+k');
  await page.getByPlaceholder('Search pages, items and help').fill('schedules');
  await page.waitForTimeout(400);
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/\/groups\/schedules/);
  expect(app.page).toBe(page);
});

test('policy report explains what applies', async ({ app, page }) => {
  await page.goto('/reports/policy');
  await app.pick('Device', /.+/);
  await app.button('Check').click();
  await expect(page.getByText('Effective settings')).toBeVisible();
});

test('device window: every tab', async ({ app, page }) => {
  await page.goto('/devices');
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  const dialog = app.dialog();
  await expect(dialog).toBeVisible();
  const names = await dialog.getByRole('tab').allInnerTexts();
  expect(names).not.toContain('Logs'); // only for a debug build
  for (const name of names) {
    await dialog.getByRole('tab', { name, exact: true }).click();
    await page.waitForLoadState('networkidle');
  }
});

test('the app follows the chosen language', async ({ app, page }) => {
  // Somebody else's account, so that the other tests keep reading English.
  await app.api('POST', '/users/builtin', { username: 'polyglot', name: 'Polyglot', email: '', password: 'demo-demo-demo', isAdmin: true, groups: [] });
  await page.context().clearCookies();
  await app.signIn('polyglot');
  const me = await app.api('GET', '/me');
  const words: Record<string, string> = { fr: 'Réglages', de: 'Einstellungen', it: 'Impostazioni', en: 'Settings' };
  for (const [language, settings] of Object.entries(words)) {
    await app.api('PUT', '/me', { name: me.name, email: me.email, theme: me.theme, timezone: me.timezone, dateFormat: me.dateFormat, language });
    await page.goto('/dashboard');
    await expect(page.getByText(settings, { exact: true }).first()).toBeVisible();
  }
});

/** How far the darkest and the lightest point of an element are apart, as a person sees it. */
async function contrast(page: Page, what: Locator) {
  const png = (await what.screenshot({ animations: 'disabled' })).toString('base64');
  return page.evaluate(async (data) => {
    const img = new Image();
    img.src = `data:image/png;base64,${data}`;
    await img.decode();
    const c = Object.assign(document.createElement('canvas'), { width: img.width, height: img.height }).getContext('2d')!;
    c.drawImage(img, 0, 0);
    // Without the edges, where the borders are.
    const px = c.getImageData(4, 4, img.width - 8, img.height - 8).data;
    let min = 255, max = 0;
    for (let i = 0; i < px.length; i += 4) {
      min = Math.min(min, px[i + 1]!);
      max = Math.max(max, px[i + 1]!);
    }
    return max - min;
  }, png);
}

test('a ticked row still shows its name', async ({ app, page }) => {
  await page.goto('/children');
  const row = page.getByRole('main').locator('tbody tr').last();
  const name = row.locator('td').nth(1);
  const before = await contrast(page, name);
  await row.getByRole('checkbox').check();
  await page.mouse.move(0, 0);
  await expect(app.button('Clear selection')).toBeVisible();
  expect(await contrast(page, name)).toBeGreaterThan(before / 2);
});

test('the browser tab is named after the page', async ({ app, page }) => {
  await expect(page).toHaveTitle('Dashboard · Themis');
  await page.goto('/groups/schedules');
  await expect(page).toHaveTitle('Schedules · Policy groups · Themis');
  await page.getByRole('navigation').getByText('Reports', { exact: true }).click();
  await expect(page).toHaveTitle(/Reports · Themis$/);
  expect(app.page).toBe(page);
});
