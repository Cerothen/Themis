import { expect, test } from './app';

// A picture that was just taken away may still be asked for once.
test.beforeEach(({ allow }) => { allow.push(/^404 GET \/api\/v1\/branding\//); });

test('another name, logo and colour show everywhere', async ({ app, page }) => {
  await page.goto('/settings/branding');
  await page.getByRole('textbox', { name: 'Name', exact: true }).fill('Kids Table');
  await page.getByRole('textbox', { name: 'Text on the sign-in page' }).fill('Ask Alex for an account.');
  await page.getByRole('textbox', { name: 'Color' }).fill('nonsense');
  await expect(app.button('Save')).toBeDisabled();
  await page.getByRole('textbox', { name: 'Color' }).fill('#e8590c');
  await page.keyboard.press('Tab');
  await app.button('Save').click();
  await expect(page.getByRole('banner').getByText('Kids Table')).toBeVisible();
  await expect(page).toHaveTitle('Branding · Settings · Kids Table');
  await expect(app.button('Save')).toBeDisabled();
  await page.screenshot({ path: 'test-results/branding.png', fullPage: true });

  const at = await app.api('GET', '/branding');
  expect(at.color).toBe('#e8590c');
  expect(await page.evaluate(() => fetch('/manifest.webmanifest').then((r) => r.json()).then((m) => m.name))).toBe('Kids Table');

  await app.button('Account').click();
  await page.getByRole('menuitem', { name: 'Sign out' }).click();
  // The settings show the same words, until the sign-in page takes their place.
  await expect(page.getByLabel('Username')).toBeVisible();
  await expect(page.getByText('Ask Alex for an account.')).toBeVisible();
  await expect(page.getByText('Kids Table')).toBeVisible();
  await page.screenshot({ path: 'test-results/branding-login.png' });
  await app.signIn();
  await app.api('PUT', '/branding', { name: '', shortName: '', color: '', loginText: '' });
});

test('a logo is uploaded and taken away', async ({ app, page }) => {
  await page.goto('/settings/branding');
  const picture = await page.evaluate(() => { const c = document.createElement('canvas'); c.width = 80; c.height = 40; const x = c.getContext('2d')!; x.fillStyle = '#e8590c'; x.fillRect(0, 0, 80, 40); return c.toDataURL('image/png').split(',')[1]; });
  await page.locator('input[type=file]').first().setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: Buffer.from(picture, 'base64') });
  await expect(page.getByRole('img', { name: 'Logo' })).toHaveAttribute('data-own', 'true');
  await expect(page.locator('link[rel=icon]')).toHaveAttribute('href', /branding\/logo/);
  await app.button('Remove the logo').click();
  await expect(page.getByRole('img', { name: 'Logo' })).toHaveAttribute('data-own', 'false');
});

test('another background, wordmark and picture', async ({ app, page }) => {
  await page.goto('/settings/branding');
  await page.getByText('Blocks', { exact: true }).click();
  await app.button('Save').click();
  await expect.poll(async () => (await app.api('GET', '/branding')).background).toBe('blocks');
  const picture = await page.evaluate(() => { const c = document.createElement('canvas'); c.width = 320; c.height = 180; const x = c.getContext('2d')!; x.fillStyle = '#4263eb'; x.fillRect(0, 0, 320, 180); return c.toDataURL('image/png').split(',')[1]; });
  const file = { name: 'x.png', mimeType: 'image/png', buffer: Buffer.from(picture, 'base64') };
  await page.locator('input[type=file]').nth(1).setInputFiles(file);
  await expect(page.getByRole('banner').locator('img[src*="branding/wordmark"]')).toBeVisible();
  await app.button('Remove the wordmark').click();
  await expect(page.getByRole('banner').locator('img[src*="branding/wordmark"]')).toHaveCount(0);
  await page.locator('input[type=file]').nth(2).setInputFiles(file);
  await expect(page.getByText('Own picture', { exact: true })).toBeVisible();
  expect((await app.api('GET', '/branding')).background).toBe('picture');
  await app.button('Remove the picture').click();
  await expect.poll(async () => (await app.api('GET', '/branding')).background).toBe('hill');
});
