import { expect, test } from './app';

test.describe(() => {
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the fixture names from the pattern
  test.use({ allow: async ({}, use) => { await use([/^422 PUT \/api\/v1\/signing-key$/, /^401 GET \/api\/v1\/me$/]); } });

  test('a parent provides their own key for signing apps', async ({ app, page }) => {
    await page.goto('/settings/agents');
    await expect(page.getByText('Made by this server')).toBeVisible();
    await page.locator('input[type=file]').last().setInputFiles('../server/internal/signing/testdata/studio.p12');
    const password = page.getByLabel('Keystore password');
    const use = page.getByRole('button', { name: 'Use your own key' }).last();
    await password.fill('wrong');
    await use.click();
    await app.button('Change key').click();
    await expect(page.getByText('the password is wrong')).toBeVisible();
    await password.fill('secret1');
    await use.click();
    await app.button('Change key').click();
    await expect(page.getByText('CN=Test')).toBeVisible();
    await page.screenshot({ path: 'test-results/signing.png', fullPage: true });
    await app.button('Make a new key').click();
    await app.button('Change key').click();
    await expect(page.getByText('Made by this server')).toBeVisible();
  });
});

test('debug apps are marked in the list', async ({ app, page }) => {
  const pkg = { id: 'a', os: 'android', name: 'themis.apk', version: 'd26.12.240147', sha256: '', size: 1, isDefault: true, debug: true, createdAt: '2026-12-24T01:47:00Z' };
  await page.route('**/api/v1/agents', (route) => route.fulfill({ json: [pkg, { ...pkg, id: 'b', name: 'other.apk', isDefault: false, debug: false }] }));
  await page.goto('/settings/agents');
  await expect(app.button('Upload')).toBeVisible();
  await expect(page.getByText('themis.apk (DEBUG)')).toBeVisible();
  await expect(page.getByText('other.apk', { exact: true })).toBeVisible();
});
