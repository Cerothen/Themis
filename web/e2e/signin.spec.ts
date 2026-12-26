import { expect, test } from './app';

test.use({ allow: async ({}, use) => { await use([/^401 GET \/api\/v1\/me$/, /^422 PUT .*forward-auth$/]); } }); // eslint-disable-line no-empty-pattern

test('sign-in settings: a wrong provider is explained and the server goes on', async ({ app, page }) => {
  await page.goto('/settings/sign-in');
  await expect(page.getByText('/api/v1/auth/oidc/callback')).toBeVisible();
  await page.getByLabel('Issuer address').fill('http://127.0.0.1:9/nothing');
  await page.getByLabel('Client ID').fill('themis');
  await app.button('Test').click();
  await expect(page.getByRole('alert').filter({ hasText: '127.0.0.1:9' })).toBeVisible();
  await page.getByRole('switch', { name: 'Sign in through an identity provider' }).click();
  await page.getByLabel('Client secret').first().fill('s3cret-value');
  await app.button('Save').first().click();
  await expect(page.getByText('Not working').first()).toBeVisible();
  const kept = await app.api('GET', '/settings/sign-in');
  expect(kept.oidc).toMatchObject({ enabled: true, clientId: 'themis', hasSecret: true });
  expect(JSON.stringify(kept)).not.toContain('s3cret-value');

  await page.getByRole('switch', { name: 'Trust the sign-in of the reverse proxy' }).click();
  await expect(page.getByText('Only one of the two can be on.')).toBeVisible();
  const proxies = page.getByRole('combobox', { name: 'Addresses of the proxy' });
  await proxies.fill('nonsense');
  await proxies.press('Enter');
  await expect(page.getByText('Use an IP address such as').first()).toBeVisible();
  await expect(app.button('Save').last()).toBeDisabled();
  await app.api('PUT', '/settings/sign-in/oidc', { ...kept.oidc, enabled: false });
});

test('themes show themselves while choosing', async ({ app, page }) => {
  const color = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);
  const before = await color();
  await page.locator('header').getByRole('button').last().click();
  await page.getByRole('menuitem', { name: /settings/i }).first().click();
  await page.getByRole('combobox', { name: 'Theme' }).click();
  await page.getByRole('option').filter({ hasNot: page.locator('[aria-selected=true]') }).nth(3).hover();
  await expect.poll(color).not.toBe(before);
  await page.keyboard.press('Escape');
  await expect.poll(color).toBe(before);
  void app;
});
