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
