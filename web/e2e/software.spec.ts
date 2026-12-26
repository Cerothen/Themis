import type { Page } from '@playwright/test';
import { expect, test } from './app';

const file = (name: string) => ({ name, mimeType: 'application/octet-stream', buffer: Buffer.from(`MZ ${name}`) });
async function upload(page: Page, name: string, version: string) {
  await page.getByRole('button', { name: 'Upload software' }).click();
  const box = page.getByRole('dialog').last();
  await box.locator('input[type=file]').setInputFiles(file(name));
  await box.getByLabel('Name', { exact: true }).fill('Browser Test Notes');
  await box.getByLabel('Program', { exact: true }).fill('testnotes.exe');
  await box.getByLabel('Version', { exact: true }).fill(version);
  await box.getByRole('button', { name: 'Save', exact: true }).click();
}

test('software is uploaded, has one active version, goes on several devices and into software groups', async ({ app, page }) => {
  await page.goto('/software/windows');
  await upload(page, 'notes-1.exe', '1.9');
  const row = (version: string) => page.getByRole('row', { name: new RegExp(`Browser Test Notes.*${version.replace('.', '\\.')}`) });
  await expect(row('1.9')).toContainText('Active');
  // A newer one asks whether devices should get it.
  await upload(page, 'notes-2.exe', '1.10');
  await expect(page.getByText('Make 1.10 the active version?')).toBeVisible();
  await page.getByRole('button', { name: 'Keep 1.9' }).click();
  await expect(row('1.9')).toContainText('Active');
  await expect(row('1.10')).toContainText('Latest');
  await row('1.10').getByRole('button').last().click();
  await page.getByRole('menuitem', { name: 'Make active' }).click();
  await expect(row('1.10')).toContainText('Active');
  await expect(row('1.9')).not.toContainText('Active');

  // The filter by name shows every version of that software and nothing else; its id finds it too.
  await app.button('Filter Name').click();
  await page.getByPlaceholder('Name', { exact: true }).fill('testnotes.exe');
  await page.getByRole('option', { name: 'Browser Test Notes' }).click();
  await page.keyboard.press('Escape');
  await expect(page.locator('tbody tr')).toHaveCount(2);
  await page.getByRole('button', { name: 'Clear all' }).click();

  // Both versions ticked: the devices get the active one.
  await page.route('**/api/v1/app-files/push', (route) => {
    const b = route.request().postDataJSON() as { fileIds: string[]; deviceIds: string[] };
    return route.fulfill({ json: b.deviceIds.flatMap((deviceId, i) => b.fileIds.map((fileId) => (i ? { fileId, deviceId, error: 'out of room' } : { fileId, deviceId, command: 'c1' }))) });
  });
  // The devices may take a moment; until then there is nothing to tick.
  await page.route('**/api/v1/devices?*', async (route) => { await new Promise((r) => { setTimeout(r, 700); }); await route.continue(); });
  await row('1.9').getByRole('checkbox').check();
  await row('1.10').getByRole('checkbox').check();
  await app.button('Install on devices').click();
  const box = app.dialog();
  await expect(box.getByText('Browser Test Notes 1.10')).toBeVisible();
  await expect(box.getByText('Browser Test Notes 1.9')).toHaveCount(0);
  await box.getByRole('checkbox', { name: 'All devices' }).check();
  await box.getByRole('button', { name: /^Install on \d+ devices?$/ }).click();
  await expect(box.getByRole('row', { name: /Browser Test Notes 1\.10.*Sent/ })).toBeVisible();
  await box.getByRole('button', { name: 'Close' }).last().click();

  // The library is offered in software groups, with a symbol that names the version.
  await page.goto('/groups/software');
  await app.button('New software group').click();
  await app.dialog().getByRole('textbox', { name: 'Name', exact: true }).fill('Browser test programs');
  await app.pick('Operating system', 'Windows');
  await app.tab('Apps');
  await page.getByPlaceholder('Name or package').fill('test notes');
  await expect(page.getByRole('option', { name: /testnotes\.exe/ }).getByRole('img', { name: 'On this server: version 1.10' })).toBeVisible();
  await page.getByRole('option', { name: /testnotes\.exe/ }).click();
  await app.dialog().getByRole('row', { name: /testnotes\.exe/ }).getByRole('img', { name: 'On this server' }).hover();
  await expect(page.getByRole('tooltip')).toHaveText('On this server: version 1.10');
  await app.save();
});

test('a window with many tabs is wide enough to show them, and its forms stay narrow', async ({ app, page }) => {
  await page.setViewportSize({ width: 1600, height: 1000 });
  await page.goto('/devices/android');
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  const tabs = app.dialog().getByRole('tablist');
  await expect(tabs).toBeVisible();
  await expect.poll(() => tabs.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  // The window may not be drawn at its new width yet.
  await expect.poll(async () => (await app.dialog().boundingBox())!.width).toBeGreaterThan(780);
  const width = async () => (await app.dialog().boundingBox())!.width;
  await app.tab('Rules');
  expect((await app.dialog().getByRole('group').first().boundingBox())!.width).toBeLessThanOrEqual(720);
  // The policy editor has the most tabs; there is still room beside it.
  await page.setViewportSize({ width: 1920, height: 1000 });
  await page.goto('/policies/defaults');
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  await expect.poll(() => app.dialog().getByRole('tablist').evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  expect(await width()).toBeLessThanOrEqual(1440);
  // A window with few tabs keeps its width.
  await page.goto('/groups/hardware');
  await app.button('New hardware group').click();
  expect(await width()).toBe(780);
});
