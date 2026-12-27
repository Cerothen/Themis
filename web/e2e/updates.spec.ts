import { expect, test } from './app';

const release = (version: string, prerelease = true) => ({ version, prerelease, url: `https://example.org/${version}`, notes: `What is new in ${version}`, published: '2026-12-20T12:00:00Z' });
const state = (more: object) => ({
  current: 's26.12.201200', latest: release('s26.12.221200'), available: true, checkedAt: '2026-12-22T12:00:00Z', install: { how: 'helper' },
  settings: { mode: 'notify', previews: true, intervalHours: 24 }, agents: { systems: [], available: false, running: false }, releases: [release('s26.12.221200'), release('s26.12.201200')], ...more,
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
  const box = page.getByRole('dialog').getByLabel('Get the latest agents');
  await expect(box).not.toBeChecked();
  await box.check();
  await page.getByRole('dialog').getByRole('button', { name: 'Install', exact: true }).click();
  await expect(page.getByText('Installing s26.12.221200')).toBeVisible();
  expect(asked).toEqual({ version: 's26.12.221200', agents: true });
  // The new version answers: the page loads itself again once nobody touches it.
  const loaded = page.waitForEvent('load', { timeout: 20_000 });
  now = state({ current: 's26.12.221200', available: false });
  build = 'new';
  await loaded;
  await expect(page.getByText('Up to date')).toBeVisible();
});

test('newer agents are offered without a newer server', async ({ app, page }) => {
  let now: object = state({ current: 's26.12.221200', available: false, agents: { version: 's26.12.221200', systems: ['android', 'windows'], available: true, running: false } });
  await page.route('**/api/v1/updates', (r) => r.fulfill({ json: now }));
  await page.route('**/api/v1/updates/agents', (r) => { now = state({ current: 's26.12.221200', available: false, agents: { version: 's26.12.221200', systems: ['android', 'windows'], available: true, running: true } }); return r.fulfill({ status: 202, json: now }); });
  await page.goto('/settings/updates');
  await expect(page.getByText('Release s26.12.221200 has newer agents than this server keeps: Android, Windows.')).toBeVisible();
  await page.screenshot({ path: 'test-results/updates-agents.png', fullPage: true });
  await app.button('Get the agents').click();
  await expect(page.getByText('Getting the latest agents')).toBeVisible();
  now = state({ current: 's26.12.221200', available: false });
  await expect(page.getByText('Getting the latest agents')).toBeHidden({ timeout: 10_000 });
});

test('the choice when to update is kept, and a build of one’s own says so', async ({ app, page }) => {
  await page.goto('/settings/updates');
  await expect(page.getByText('This is a development build.')).toBeVisible();
  await app.pick('New versions', 'Install by itself');
  await expect(page.getByText('Makes a backup, installs and restarts')).toBeVisible();
  await page.getByLabel('Get the latest agents').click(); // ticked once the server has kept it
  await expect(page.getByLabel('Get the latest agents')).toBeChecked();
  await page.reload();
  await expect(page.getByLabel('Get the latest agents')).toBeChecked();
  await expect(page.getByText('Makes a backup, installs and restarts')).toBeVisible();
  await app.pick('New versions', 'Tell administrators');
  await expect(page.getByText('Shows it here and sends a notification.')).toBeVisible();
  await page.getByLabel('Get the latest agents').click();
  await expect(page.getByLabel('Get the latest agents')).not.toBeChecked();
});
