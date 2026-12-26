import { expect, test } from './app';

test('the app has a name of this server, changed only by typing the UUID and the password', async ({ app, page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.goto('/settings/agents');
  const before = await app.api('GET', '/app-id');
  expect(before.packageName).toBe(`app.themis.uid${before.uuid.replaceAll('-', '')}`);
  const box = page.getByRole('group', { name: 'Name of the Android app' });
  await expect(box.getByText(before.packageName, { exact: true })).toBeVisible();

  await box.getByRole('button', { name: 'Change the name' }).click();
  const dialog = app.dialog();
  await expect(dialog.getByText('This is almost always a bad idea')).toBeVisible();
  const field = dialog.getByRole('textbox', { name: 'Type the current UUID' });
  await page.evaluate((v) => navigator.clipboard.writeText(v), before.uuid);
  await field.focus();
  await page.keyboard.press('ControlOrMeta+V');
  await expect(page.getByText('Pasting is off here.')).toBeVisible();
  await expect(field).toHaveValue('');
  const go = dialog.getByRole('button', { name: 'Change the name' });
  await field.fill(before.uuid.replace(/.$/, (c: string) => (c === '0' ? '1' : '0')));
  await dialog.locator('input[type=password]').fill('demo-demo-demo');
  await expect(dialog.getByText('This is not the current UUID.')).toBeVisible();
  await expect(go).toBeDisabled();
  await field.fill('');
  await field.pressSequentially(before.uuid);
  await go.click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  const after = await app.api('GET', '/app-id');
  expect(after.uuid).not.toBe(before.uuid);

  // And back; the password was given a moment ago.
  await box.getByRole('row').filter({ hasText: before.packageName }).getByRole('button', { name: 'Go back to this name' }).click();
  await expect(app.dialog().locator('input[type=password]')).toHaveCount(0);
  await app.dialog().getByRole('textbox', { name: 'Type the current UUID' }).pressSequentially(after.uuid);
  await app.dialog().getByRole('button', { name: 'Go back to this name' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect((await app.api('GET', '/app-id')).uuid).toBe(before.uuid);
});

test('a device that no push can wake offers to install ntfy', async ({ app, page }) => {
  const devices = await app.api('GET', '/devices?os=android');
  const states = await Promise.all(devices.map((d: { id: string }) => app.api('GET', `/devices/${d.id}/status`)));
  const quiet = states.find((s: { wake?: string }) => !s.wake);
  await page.goto(`/devices/android?id=${quiet.id}`);
  await app.dialog().getByRole('tab', { name: 'Status' }).first().click();
  await app.dialog().getByRole('button', { name: 'Install ntfy from Google Play' }).click();
  await expect(app.dialog().getByText('The device installs it at its next check-in')).toBeVisible();
  const sent = (await app.api('GET', `/devices/${quiet.id}/commands`)).find((c: { kind: string }) => c.kind === 'install_app');
  expect(sent.payload).toMatchObject({ source: 'play', id: 'io.heckel.ntfy' });
  await app.api('DELETE', `/devices/${quiet.id}/commands/${sent.id}`);
});
