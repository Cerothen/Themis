import { expect, test } from './app';

test('sign-in says what went wrong', async ({ page }) => {
  await page.goto('/login?error=domain');
  await expect(page.getByText('Accounts from this email domain')).toBeVisible();
  await page.getByLabel('Username').fill('demo');
  await page.locator('input[type=password]').fill('wrong');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('alert')).toBeVisible();
  await expect(page).toHaveURL(/login/);
});

test('a new person gets an account and a new password', async ({ app, page }) => {
  await page.goto('/settings/users');
  await app.button('New user').click();
  await app.dialog().getByLabel('Username').fill('sitter');
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).fill('Sitter');
  await app.dialog().locator('input[type=password]').fill('longenough1');
  await app.save();
  await page.locator('tr', { hasText: 'Sitter' }).getByRole('button', { name: 'Edit' }).click();
  await page.getByLabel('New password').fill('anotherlong2');
  await app.button('Reset password').click();
  await expect(page.getByText('Password changed')).toBeVisible();
});

test('an access token is shown once', async ({ app, page }) => {
  await app.button('Account').click();
  await page.getByRole('menuitem', { name: 'Personal settings' }).click();
  await page.getByRole('tab', { name: 'Access tokens' }).click();
  await app.pick('Permissions', /.+/);
  await page.keyboard.press('Tab');
  await page.getByRole('textbox', { name: 'Name', exact: true }).last().fill('Script');
  await app.button('Create token').click();
  await expect(page.getByText('Copy this token now')).toBeVisible();
});

test.describe('notifications', () => {
  test.beforeEach(async ({ context, page }) => {
    await context.grantPermissions(['notifications']);
    // A browser gets its push address from its maker's servers; this one makes it up.
    await page.addInitScript(() => {
      let now: unknown = null;
      const made = { endpoint: 'https://push.invalid/e2e', toJSON: () => ({ keys: { p256dh: 'BPub', auth: 'YXV0aA' } }), unsubscribe: async () => { now = null; sessionStorage.removeItem('sub'); return true; } };
      if (sessionStorage.getItem('sub')) now = made;
      PushManager.prototype.getSubscription = async () => now as PushSubscription;
      PushManager.prototype.subscribe = async () => { now = made; sessionStorage.setItem('sub', '1'); return made as unknown as PushSubscription; };
    });
  });

  test('this browser is set up like any other target', async ({ app, page }) => {
    await page.goto('/settings/notifications');
    await app.button('Notify this browser').click();
    const dialog = app.dialog();
    await expect(dialog.getByRole('textbox', { name: 'Name', exact: true })).toHaveValue(/Chrome/);
    await expect(dialog.getByRole('checkbox').first()).toBeChecked();
    await dialog.getByRole('checkbox').first().uncheck();
    await app.save();
    const row = page.locator('tr', { hasText: /Chrome/ });
    await expect(row).toBeVisible();
    await expect(row.getByText('This browser')).toBeVisible();
    await expect(app.button('Notify this browser')).toHaveCount(0);
    await page.reload();
    await expect(row.getByText('This browser')).toBeVisible();
    await row.getByRole('button').last().click();
    await page.getByRole('menuitem', { name: 'Delete' }).click();
    await app.dialog().getByRole('button', { name: 'Delete' }).click();
    await expect(row).toHaveCount(0);
    await expect(app.button('Notify this browser')).toBeVisible();
  });

  test('another service, in another language', async ({ app, page }) => {
    await page.goto('/settings/notifications');
    await app.button('Add target').click();
    const dialog = app.dialog();
    await dialog.getByRole('textbox', { name: 'Name', exact: true }).fill('Phone');
    await app.pick('Service', 'ntfy');
    await app.pick('Language', 'Deutsch');
    for (const field of await dialog.getByRole('textbox').all()) if ((await field.getAttribute('required')) !== null && !(await field.inputValue())) await field.fill('https://ntfy.sh/family');
    await app.save();
    await expect(page.locator('tr', { hasText: 'Phone' })).toBeVisible();
  });
});

test('signing out shows the sign-in page', async ({ app, page }) => {
  await page.goto('/devices');
  await app.button('Account').click();
  await page.getByRole('menuitem', { name: 'Sign out' }).click();
  await expect(page.getByLabel('Username')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Account' })).toHaveCount(0);
  await page.getByLabel('Username').fill('demo');
  await page.locator('input[type=password]').fill('demo-demo-demo');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('heading', { name: 'Devices' }).or(page.getByText('Devices')).first()).toBeVisible();
  await expect(app.button('Account')).toBeVisible();
});
