import { expect, test, Themis } from './app';

// The wrong code and the wrong password are part of these tests.
test.use({ allow: async ({}, use) => { await use([/^401 GET \/api\/v1\/me$/, /^403 POST \/api\/v1\/(auth\/second-step|me\/confirm)$/]); } }); // eslint-disable-line no-empty-pattern

/** The code that an authenticator app shows for a secret, `ahead` codes from now. */
const codeOf = (secret: string, ahead = 0) => {
  const bits = [...secret].map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('');
  const key = new Uint8Array((bits.match(/.{8}/g) ?? []).map((b) => parseInt(b, 2)));
  const step = new DataView(new ArrayBuffer(8));
  step.setUint32(4, Math.floor(Date.now() / 30_000) + ahead);
  return crypto.subtle.importKey('raw', key, { name: 'HMAC', hash: 'SHA-1' }, false, ['sign'])
    .then((k) => crypto.subtle.sign('HMAC', k, step.buffer))
    .then((sum) => {
      const v = new DataView(sum);
      return String((v.getUint32(v.getUint8(19) & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0');
    });
};

async function newPerson(app: Themis, username: string) {
  await app.api('POST', '/users/builtin', { username, name: username, email: '', password: 'demo-demo-demo', isAdmin: false, groups: [] });
}

async function openSecurity(app: Themis) {
  await app.button('Account').click();
  await app.page.getByRole('menuitem', { name: 'Personal settings' }).click();
  await app.page.getByRole('tab', { name: 'Sessions' }).click();
}

const password = (app: Themis) => app.page.getByLabel('Your password, to change these');

test('codes from an app, and a recovery code', async ({ app, page, browser }) => {
  await newPerson(app, 'coder');
  const context = await browser.newContext({ baseURL: new URL(page.url()).origin });
  const mine = new Themis(await context.newPage());
  await mine.signIn('coder');
  await openSecurity(mine);
  await password(mine).fill('not my password');
  await mine.page.getByRole('button', { name: 'Change', exact: true }).click();
  await expect(mine.page.getByText('Wrong password.')).toBeVisible();
  await password(mine).fill('demo-demo-demo');
  await password(mine).press('Enter');
  await mine.button('Set up an app').click();
  const secret = await mine.dialog().locator('code').first().innerText();
  await mine.page.getByLabel('Code the app shows now').fill(await codeOf(secret, -1));
  await mine.button('Turn on').click();
  await expect(mine.page.getByText('Recovery codes: keep them now')).toBeVisible();
  const recovery = await mine.dialog().locator('code').first().innerText();
  expect(recovery).toMatch(/^[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$/);
  await mine.button('I have kept them').click();
  await expect(mine.page.getByText('10 recovery codes left')).toBeVisible();

  for (const how of ['app', 'recovery']) {
    await context.clearCookies();
    await mine.page.goto('/login');
    await mine.page.getByLabel('Username').fill('coder');
    await mine.page.locator('input[type=password]').fill('demo-demo-demo');
    await mine.page.keyboard.press('Enter');
    await expect(mine.page.getByRole('heading', { name: 'Second step' })).toBeVisible();
    await mine.page.getByLabel('Code').fill('000000');
    await mine.page.keyboard.press('Enter');
    await expect(mine.page.getByText('Wrong code.')).toBeVisible();
    await mine.page.getByLabel('Code').fill(how === 'app' ? await codeOf(secret) : recovery);
    await mine.page.keyboard.press('Enter');
    await mine.page.waitForURL('**/dashboard');
  }
  await context.close();

  // An administrator helps somebody who lost everything.
  await page.goto('/settings/users');
  await page.locator('tr', { hasText: 'coder' }).getByRole('button', { name: 'Edit' }).click();
  await app.button('Turn off').click();
  await page.getByRole('dialog', { name: 'Turn the second step off?' }).getByRole('button', { name: 'Turn off' }).click();
  await expect(page.getByText('The second step is off.')).toBeVisible();
});

test('a passkey signs in by itself', async ({ app, page, browser }) => {
  await newPerson(app, 'keeper');
  // Passkeys need a name, not an IP address.
  const context = await browser.newContext({ baseURL: new URL(page.url()).origin.replace('127.0.0.1', 'localhost') });
  const mine = new Themis(await context.newPage());
  const cdp = await context.newCDPSession(mine.page);
  await cdp.send('WebAuthn.enable');
  await cdp.send('WebAuthn.addVirtualAuthenticator', { options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });
  await mine.signIn('keeper');
  await openSecurity(mine);
  await password(mine).fill('demo-demo-demo');
  await password(mine).press('Enter');
  await mine.page.getByLabel('Name for the passkey').fill('This laptop');
  await mine.button('Add a passkey').click();
  await expect(mine.page.getByText('Recovery codes: keep them now')).toBeVisible();
  await expect(mine.page.getByRole('cell', { name: 'This laptop' })).toBeVisible();

  await context.clearCookies();
  await mine.page.goto('/login');
  await mine.button('Use a passkey').click();
  await mine.page.waitForURL('**/dashboard');
  await context.close();
});
