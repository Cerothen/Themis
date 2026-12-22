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

test('time added on the dashboard', async ({ app, page }) => {
  await expect(page.getByText('Right now')).toBeVisible();
  await app.button(/^\+/).first().click();
  await expect(page.getByText('Saved').first()).toBeVisible();
});

test('search finds pages and opens them', async ({ app, page }) => {
  await page.keyboard.press('Control+k');
  await page.getByPlaceholder('Search pages and items').fill('schedules');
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
