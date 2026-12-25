import { expect, test } from './app';

test.describe.configure({ mode: 'serial' });

/** The dashboard's quick actions reach every child that was chosen, and nobody else. */
test('extra time and changed rules for several children at once', async ({ app, page }) => {
  for (const name of ['Quick One', 'Quick Two']) await app.api('POST', '/children', { name, grade: '3', arcade: [], avatarKind: 'symbol', avatarSymbol: '', reducedMotion: false, colorblindMode: false, highContrast: false });
  type Live = { children: { id: string; name: string; tempMode?: string }[] };
  const modes = async () => Object.fromEntries(((await app.api('GET', '/live')) as Live).children.map((c) => [c.name, c.tempMode]));
  await page.goto('/dashboard');
  const quick = page.getByRole('region', { name: 'Quick actions' });
  await expect(quick.getByText('Choose who it is for.')).toBeVisible();
  await expect(quick.getByRole('button', { name: 'No access' })).toBeDisabled();

  const chip = (name: string) => quick.locator('label', { hasText: name });
  await chip('Quick One').click();
  await chip('Quick Two').click();
  await quick.getByText('2h', { exact: false }).first().click();
  const before = await modes();
  await quick.getByRole('button', { name: 'No access' }).click();
  await expect(page.getByText(/Quick One, Quick Two: No access until/)).toBeVisible();
  expect(await modes()).toEqual({ ...before, 'Quick One': 'no_access', 'Quick Two': 'no_access' });
  await expect(page.getByText(/^No access until/).first()).toBeVisible();

  // The newest counts.
  await chip('Quick One').click();
  await quick.getByRole('button', { name: 'Time limited' }).click();
  await page.getByRole('menuitem', { name: '30m', exact: true }).click();
  await expect(page.getByText(/^Quick Two: Time limited \(30m\) until/)).toBeVisible();
  expect(await modes()).toEqual({ ...before, 'Quick One': 'no_access', 'Quick Two': 'time_limited' });
  const two = ((await app.api('GET', '/live')) as Live).children.find((c) => c.name === 'Quick Two')!;
  expect(await app.api('GET', `/children/${two.id}/temp-windows`), 'the limit is all there is').toMatchObject([{ limitMinutes: 30, earningAllowed: false, allowBank: false }]);

  await quick.getByRole('button', { name: /^\+15m/ }).click();
  await expect(page.getByText('Quick Two: 15m extra')).toBeVisible();
  expect((await modes())['Quick Two'], 'extra time leaves the limited window running').toBe('time_limited');
  await page.screenshot({ path: 'test-results/quick-actions.png' });

  await chip('All').click();
  await quick.getByRole('button', { name: 'Back to the usual rules' }).click();
  await expect(page.getByText(/the usual rules apply again/)).toBeVisible();
  await expect.poll(async () => Object.values(await modes()).filter(Boolean)).toEqual([]);
  await expect(quick.getByRole('button', { name: 'Back to the usual rules' })).toHaveCount(0);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  await quick.waitFor();
  await page.waitForTimeout(600);
  await page.screenshot({ path: 'test-results/quick-actions-phone.png' });
  const { children } = (await app.api('GET', '/live')) as Live;
  for (const c of children.filter((x) => x.name.startsWith('Quick '))) await app.api('DELETE', `/children/${c.id}`);
});
