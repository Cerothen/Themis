import { expect, test } from './app';

const pages = ['dashboard', 'children', 'children/chores', 'children/requests', 'devices', 'devices/windows', 'devices/macos', 'devices/ios', 'policies', 'policies/device', 'policies/defaults', 'groups', 'groups/hardware', 'groups/wifi', 'groups/domains', 'groups/phones', 'groups/schedules', 'groups/holidays', 'groups/places', 'learning', 'learning/customGames', 'learning/gameGroups', 'learning/earning', 'reports', 'reports/activity', 'reports/learning', 'reports/policy', 'reports/location', 'settings', 'settings/branding', 'settings/updates', 'settings/users', 'settings/sign-in', 'settings/notifications', 'settings/agents', 'settings/audit'];

test('every page has a help link that opens its document', async ({ app: { page } }) => {
  for (const p of pages) {
    await page.goto(`/${p}`);
    await page.getByRole('main').getByRole('link', { name: 'Help' }).first().click();
    const help = page.getByRole('dialog');
    await expect(help.getByRole('heading').first(), p).toBeVisible();
    await expect(help.getByText('This help page doesn’t exist.')).toHaveCount(0);
  }
});

test('a built-in game has its own section behind the help of its window', async ({ app: { page } }) => {
  await page.goto('/learning');
  await page.locator('tr', { has: page.getByText('Tangram', { exact: true }) }).getByRole('button', { name: 'Try' }).click();
  await page.getByRole('dialog', { name: 'Tangram' }).getByRole('link', { name: 'Help' }).click();
  await expect(page.locator('#help-tangram')).toBeInViewport();
});

test('the help page: contents, links, pictures, search', async ({ app: { page } }) => {
  await page.goto('/dashboard');
  await page.getByRole('navigation').getByText('Help', { exact: true }).click();
  await expect(page).toHaveURL(/\/help$/);
  await page.getByRole('link', { name: 'Schedules and holidays' }).first().click();
  await expect(page).toHaveURL(/\/help\/guide\/schedules\.md$/);
  const picture = page.getByRole('img', { name: 'A schedule', exact: true });
  await expect.poll(() => picture.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(500);
  await page.screenshot({ path: 'test-results/help.png' });
  await picture.click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  // A link to a heading of another document, and back again.
  await page.getByRole('link', { name: 'The bank', exact: true }).first().click();
  await expect(page).toHaveURL(/time-and-bank\.md#the-bank$/);
  await expect(page.locator('#help-the-bank')).toBeInViewport();
  await page.goBack();
  await expect(page).toHaveURL(/schedules\.md$/);
  await page.getByRole('searchbox', { name: 'Search the help' }).fill('quiet hours');
  await page.getByRole('link', { name: /Targets/ }).first().click();
  await expect(page).toHaveURL(/notifications\.md#targets$/);
});

test('on a phone, Contents shows the list of documents', async ({ app: { page } }) => {
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto('/help');
  await expect(page.getByRole('heading', { name: 'Help', level: 1 })).toBeVisible();
  const contents = page.getByRole('dialog', { name: 'Contents' });
  await page.getByRole('button', { name: 'Contents' }).click();
  await contents.getByRole('link', { name: 'Schedules and holidays' }).click();
  await expect(page).toHaveURL(/schedules\.md$/);
  await expect(contents).toHaveCount(0);
  await expect(page.getByRole('heading', { name: 'Schedules and holidays', level: 1 })).toBeInViewport();
  // It shows where one is, also from far down, and Escape puts it away.
  await page.getByRole('button', { name: 'Contents' }).click();
  await expect(contents.locator('a[data-active]')).toHaveText('Schedules and holidays');
  await page.keyboard.press('Escape');
  await expect(contents).toHaveCount(0);
});

test('help beside an editor keeps what was typed, and closes on its own', async ({ page, app }) => {
  await page.goto('/groups');
  await app.button('New software group').click();
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).fill('Half done');
  await app.dialog().getByRole('link', { name: 'Help' }).click();
  await expect(page.getByRole('heading', { name: 'Software groups' })).toBeInViewport();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(1);
  await expect(app.dialog().getByRole('textbox', { name: 'Name', exact: true })).toHaveValue('Half done');
});

test('Ctrl+K finds help', async ({ page, app }) => {
  await page.goto('/dashboard');
  await expect(page.getByText('Right now')).toBeVisible();
  await page.keyboard.press('Control+k');
  await page.getByPlaceholder('Search pages, options, items and help').fill('anti-lockout');
  await app.dialog().getByText('Help › Server settings and backups').first().click();
  await expect(page.getByRole('heading', { name: 'Anti-lockout' })).toBeInViewport();
});

test('an (i) explains a field, and a wrong entry is refused at the field', async ({ page, app }) => {
  await page.goto('/groups/domains');
  await app.button('New domain group').click();
  await app.tab('Self-updating');
  await app.dialog().getByRole('button', { name: 'What is this?' }).first().click();
  await expect(page.getByText('The https address of a public block list.')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByText('The https address of a public block list.')).toBeHidden();
  await expect(app.dialog()).toBeVisible();
  const url = app.dialog().getByRole('textbox', { name: 'Source URL' });
  await url.fill('not an address');
  await url.blur();
  await expect(url).toHaveAttribute('aria-invalid', 'true');
  await url.fill('https://example.org/list.txt');
  await url.blur();
  await expect(url).not.toHaveAttribute('aria-invalid', 'true');
});

test.describe('signed out', () => {
  test.use({ storageState: { cookies: [], origins: [] } });
  test('the help can be read', async ({ page }) => {
    await page.goto('/help/guide/getting-started.md');
    await expect(page.getByRole('heading', { name: 'Getting started', level: 1 })).toBeVisible();
  });
});

test('agents: newest first, latest bold, badge on the active one, a newer upload asks, old ones go together', async ({ page, app }) => {
  const agent = (id: string, version: string, day: number, isDefault: boolean) => ({ id, name: version, note: '', color: '', os: 'android', version, versionCode: day, packageName: 'x', sha256: id, size: 1, isDefault, createdAt: `2026-12-${day}T10:00:00Z`, updatedAt: `2026-12-${day}T10:00:00Z` });
  const all = [agent('a', 'd26.12.200000', 20, false), agent('b', 'd26.12.210000', 21, true)];
  let chosen = '';
  await page.route('**/api/v1/agents', (r) => {
    if (r.request().method() === 'GET') return r.fulfill({ json: all });
    all.push(agent('c', 'd26.12.220000', 22, false));
    return r.fulfill({ status: 201, json: all[2] });
  });
  await page.route('**/api/v1/agents/*/default', (r) => { chosen = r.request().url(); all.forEach((a) => { a.isDefault = a.id === 'c'; }); return r.fulfill({ status: 200, json: all[2] }); });
  await page.goto('/settings/agents');
  const rows = page.locator('table').first().locator('tbody tr');
  await expect(rows).toHaveCount(2);
  await expect(rows.first()).toContainText('d26.12.210000');
  await expect(rows.first()).toContainText('Latest');
  await expect(rows.first()).toHaveCSS('font-weight', '700');
  await expect(rows.last()).toHaveCSS('font-weight', '400');
  await expect(rows.first()).toContainText('Active');
  await expect(rows.last()).not.toContainText(/Active|Latest/);
  await page.locator('input[type=file]').first().setInputFiles({ name: 'app.apk', mimeType: 'application/octet-stream', buffer: Buffer.from('x') });
  await expect(page.getByRole('group', { name: 'Upload' }).getByRole('textbox')).toHaveCount(0);
  await app.button('Upload').click();
  await expect(page.getByText('Added d26.12.220000 for Android')).toBeVisible();
  await expect(page.getByText('Make d26.12.220000 the active version?')).toBeVisible();
  await app.button('Make active').click();
  await expect.poll(() => chosen).toContain('/agents/c/default');
  await expect(rows.first()).toContainText('d26.12.220000');
  await expect(rows.first()).toHaveCSS('font-weight', '700');
  await expect(rows.first()).toContainText('Active');

  // Ticking all leaves out the active one.
  const gone: string[] = [];
  await page.route('**/api/v1/agents/*', (r) => {
    const id = r.request().url().split('/').pop()!;
    gone.push(`${r.request().method()} ${id}`);
    all.splice(all.findIndex((a) => a.id === id), 1);
    return r.fulfill({ status: 204 });
  });
  await expect(rows.first().getByRole('checkbox')).toBeDisabled();
  await page.locator('thead').getByRole('checkbox').check();
  await expect(page.getByText('2 selected')).toBeVisible();
  await app.button('Delete').click();
  await expect(app.dialog()).toContainText('Delete 2 packages?');
  await app.dialog().getByRole('button', { name: 'Delete' }).click();
  await expect(rows).toHaveCount(1);
  expect(gone.sort()).toEqual(['DELETE a', 'DELETE b']);
});
