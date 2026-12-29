import { expect, test, type Themis } from './app';

/** Ctrl+K and what to look for; the first hit with this place is chosen. */
async function search(app: Themis, text: string, place: string | RegExp, name?: string) {
  await expect(app.page.getByRole('navigation')).toBeVisible();
  await app.page.keyboard.press('Control+k');
  await app.page.getByRole('combobox', { name: 'Search', exact: true }).fill(text);
  await app.page.getByRole('option').filter({ hasText: place }).filter({ hasText: name ?? '' }).first().click();
}

test('Ctrl+K finds an option of a page and goes to it', async ({ app, page }) => {
  await search(app, 'time server', 'Settings › Server');
  await expect(page).toHaveURL(/settings\/server/);
  await expect(page.locator('[data-found]')).toBeVisible();
  await expect(page.getByRole('textbox', { name: /time server/i })).toBeFocused();
});

test('Ctrl+K asks whose option it is, and opens the editor at it', async ({ app, page }) => {
  await page.keyboard.press('Control+k');
  const box = page.getByRole('combobox', { name: 'Search', exact: true });
  await box.fill('reduce motion');
  await expect(page.getByRole('option', { name: /Reduce motion/ })).toBeVisible();
  await page.keyboard.press('Enter');
  await expect(page.getByText('In which one?')).toBeVisible();
  const second = page.getByRole('option').nth(1);
  const name = (await second.innerText()).split('\n')[0];
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await expect(app.dialog().getByRole('heading', { name })).toBeVisible();
  await expect(app.dialog().getByRole('tab', { selected: true })).toHaveText(/display/i);
  await expect(app.dialog().locator('[data-found]')).toBeVisible();
  await expect(app.dialog().getByRole('switch', { name: /motion/i })).toBeFocused();
});

test('Ctrl+K finds a setting of policies on its tab, in a group of tabs too', async ({ app, page }) => {
  await app.api('POST', '/policies', { name: 'Found policy', kind: 'device', os: 'windows', settings: {}, items: [] });
  await page.reload();
  await search(app, 'suspend', /policies/);
  await page.getByRole('option', { name: /Found policy/ }).click();
  await expect(app.dialog().getByRole('heading', { name: 'Found policy' })).toBeVisible();
  await expect(app.dialog().locator('[data-option][data-found]')).toBeInViewport();
});

test('Ctrl+K finds an option of the personal settings', async ({ app }) => {
  await search(app, 'token', 'Personal settings › ');
  await expect(app.dialog().getByRole('tab', { selected: true })).toHaveText(/tokens/i);
  await expect(app.dialog().locator('[data-found]')).toBeVisible();
});
