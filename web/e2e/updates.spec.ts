import { expect, test } from './app';

const release = (version: string, prerelease = true) => ({ version, prerelease, url: `https://example.org/${version}`, notes: `What is new in ${version}`, published: '2026-12-20T12:00:00Z' });
const state = (more: object) => ({
  current: 's26.12.201200', latest: release('s26.12.221200'), available: true, checkedAt: '2026-12-22T12:00:00Z', install: { how: 'helper' },
  settings: { mode: 'notify', previews: true, intervalHours: 24 }, releases: [release('s26.12.221200'), release('s26.12.201200')], ...more,
});

test('an administrator updates the server', async ({ app, page }) => {
  let now: object = state({});
  let build = '';
  let asked: unknown;
  await page.route('**/api/v1/updates', (r) => r.fulfill({ json: now, headers: { 'X-Web-Build': build } }));
  await page.route('**/api/v1/updates/install', (r) => { asked = r.request().postDataJSON(); now = state({ installing: 's26.12.221200' }); return r.fulfill({ status: 202, json: now }); });
  await page.goto('/settings/updates');
  await expect(page.getByText('Update available')).toBeVisible();
  await expect(page.getByText('What is new in s26.12.221200')).toBeVisible();
  await page.screenshot({ path: 'test-results/updates.png', fullPage: true });
  await app.button('Install s26.12.221200').click();
  await page.getByRole('dialog').getByRole('button', { name: 'Install', exact: true }).click();
  await expect(page.getByText('Installing s26.12.221200')).toBeVisible();
  expect(asked).toEqual({ version: 's26.12.221200' });
  // The new version answers: the page loads itself again once nobody touches it.
  const loaded = page.waitForEvent('load', { timeout: 20_000 });
  now = state({ current: 's26.12.221200', available: false });
  build = 'new';
  await loaded;
  await expect(page.getByText('Up to date')).toBeVisible();
});

test('the choice when to update is kept, and a build of one’s own says so', async ({ app, page }) => {
  await page.goto('/settings/updates');
  await expect(page.getByText('This is a development build.')).toBeVisible();
  await app.pick('New versions', 'Install by itself');
  await expect(page.getByText('Makes a backup, installs and restarts')).toBeVisible();
  await page.reload();
  await expect(page.getByText('Makes a backup, installs and restarts')).toBeVisible();
  await app.pick('New versions', 'Tell administrators');
  await expect(page.getByText('Shows it here and sends a notification.')).toBeVisible();
});
