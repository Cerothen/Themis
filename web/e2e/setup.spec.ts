import { spawn, type ChildProcess } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { expect, test, type Page } from '@playwright/test';

/** The setup is for servers that nobody has used yet, so each test gets one of its own. */
const binary = process.env.THEMIS_BINARY ?? '../dist/themis';
let server: ChildProcess;
let data: string;
let url: string;

test.beforeEach(async ({ page }, info) => {
  url = `http://127.0.0.1:${19100 + info.workerIndex}`;
  data = mkdtempSync(join(tmpdir(), 'setup-'));
  server = spawn(binary, ['serve', '--data-dir', data], { env: { ...process.env, THEMIS_LISTEN_ADDRESS: url.slice(7), THEMIS_UPDATES_RELEASES_URL: '' }, stdio: 'ignore' });
  await expect.poll(() => fetch(`${url}/healthz`).then((r) => r.ok, () => false), { timeout: 15_000 }).toBe(true);
  await page.goto(url);
  await page.getByLabel('Username').fill('parent');
  await page.getByLabel('Display name').fill('Parent');
  for (const box of await page.locator('input[type=password]').all()) await box.fill('correct horse battery');
  await page.keyboard.press('Enter');
  await expect(page.getByText('How do you want to begin?')).toBeVisible();
});
test.afterEach(async () => {
  const gone = new Promise((r) => { server.once('exit', r); });
  server.kill();
  await gone;
  rmSync(data, { recursive: true, force: true });
});

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true });
const get = <T>(page: Page, path: string) => page.evaluate(async (p) => (await fetch('/api/v1' + p)).json() as unknown, path) as Promise<T>;

test('a new server is set up with examples', async ({ page }) => {
  await button(page, 'Start with examples').click();
  await page.getByLabel('Name', { exact: true }).fill('Robin');
  await page.getByRole('combobox', { name: 'Grade' }).click();
  await page.getByRole('option', { name: '7', exact: true }).click();
  await expect(page.getByRole('radio', { name: /Teens/ })).toBeChecked();
  await button(page, 'Add child').click();

  await page.getByLabel(/^Mon – Thu/).fill('75');
  await page.getByRole('textbox', { name: /Wi-Fi/ }).fill('Family van');
  await button(page, 'Next').click();

  // Updates are off here, so the apps have to come by hand.
  await expect(page.getByText('No device can be added until the server has the apps.')).toBeVisible();
  await button(page, 'Do this later').click();
  await button(page, 'Do this later').click();
  await page.getByLabel('Remove the example child and device').check();
  await button(page, 'Finish').click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(button(page, 'Continue')).toHaveCount(0);

  const children = await get<{ id: string; name: string }[]>(page, '/children');
  expect(children.map((c) => c.name)).toEqual(['Robin']);
  expect(await get(page, '/devices')).toEqual([]);
  const policies = await get<{ id: string; name: string; triggers?: { items: { name: string }[] } }[]>(page, '/policies');
  const links = await get<{ policyIds: string[] }>(page, `/children/${children[0].id}/policies`);
  expect(links.policyIds.map((id) => policies.find((p) => p.id === id)?.name)).toEqual(['In the car', 'Teens']);
  expect(policies.find((p) => p.name === 'In the car')?.triggers?.items[0].name).toBe('Family van');
  const week = (await get<{ name: string; windows: { limitMinutes: number }[] }[]>(page, '/schedules')).find((s) => s.name === "Teens' week");
  expect(week?.windows.map((w) => w.limitMinutes)).toEqual([75, 150, 180, 180]);
  expect((await get<{ children: { childId: string }[] }[]>(page, '/chores')).every((c) => c.children.some((x) => x.childId === children[0].id))).toBe(true);
});

test('the setup can be put off, and the example device takes no commands', async ({ page }) => {
  await button(page, 'Start with examples').click();
  await expect(page.getByText('Step 1 of 5')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await page.reload();
  await expect(page.getByText('Add your first child')).toBeVisible();
  await expect(page.getByRole('dialog')).toHaveCount(0);

  await page.goto(`${url}/devices`);
  await page.locator('tr', { hasText: 'Example tablet' }).getByRole('button', { name: 'Edit' }).click();
  const window = page.getByRole('dialog').last();
  await expect(window.getByText('Nothing answers behind it')).toBeVisible();
  await expect(window.getByRole('button', { name: 'Ring' })).toHaveCount(0);
  await expect(window.getByRole('tab', { name: 'Actions' })).toHaveCount(0);
  await window.getByRole('button', { name: 'Remove the examples' }).click();
  await page.getByRole('dialog', { name: 'Remove the examples' }).getByRole('button', { name: 'Remove the examples' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.getByText('Example tablet')).toHaveCount(0);
});

test('a blank start makes nothing and asks for the apps, on a phone too', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 780 });
  await button(page, 'Start blank').click();
  await expect(page.getByText('Step 1 of 3')).toBeVisible();
  await expect(page.getByText('No device can be added until the server has the apps.')).toBeVisible();
  await page.screenshot({ path: 'test-results/setup-phone.png' });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.keyboard.press('Escape');
  await expect(page.getByText('Get the apps for your devices')).toBeVisible();
  await expect(page.getByText('Add your first child')).toHaveCount(0);
  expect(await get(page, '/children')).toEqual([]);
});
