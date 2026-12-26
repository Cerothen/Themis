import { expect, test } from './app';

test('a policy says how loud speakers and headphones may get, with a slider or a number', async ({ app, page }) => {
  await app.create('/policies', 'policy', 'Quiet ears', async () => {
    await app.tab('Device');
    const dialog = app.dialog();
    const headphones = dialog.getByRole('slider', { name: 'Loudest volume on headphones' });
    await expect(dialog.getByRole('textbox', { name: 'Loudest volume on headphones' })).toBeDisabled();
    const field = (name: string) => dialog.locator('.mantine-Stack-root').filter({ has: page.getByRole('textbox', { name }) }).last();
    await field('Loudest volume on headphones').getByText('Set', { exact: true }).click();
    await expect(headphones).toHaveAttribute('aria-valuenow', '100');
    await headphones.press('Home');
    for (let i = 0; i < 3; i++) await headphones.press('ArrowRight');
    await expect(dialog.getByRole('textbox', { name: 'Loudest volume on headphones' })).toHaveValue('3 %');
    await dialog.getByRole('textbox', { name: 'Loudest volume on headphones' }).fill('45');
    await expect(headphones).toHaveAttribute('aria-valuenow', '45');
    await field('Loudest volume on speakers').getByText('Set', { exact: true }).click();
    await dialog.getByRole('textbox', { name: 'Loudest volume on speakers' }).fill('70');
    await headphones.scrollIntoViewIfNeeded();
    await page.screenshot({ path: 'test-results/volume.png' });
    await page.setViewportSize({ width: 390, height: 800 });
    await headphones.scrollIntoViewIfNeeded();
    await page.screenshot({ path: 'test-results/volume-phone.png' });
    await page.setViewportSize({ width: 1280, height: 720 });
  });
  await page.getByText('Quiet ears', { exact: true }).first().click();
  await app.tab('Device');
  await expect(app.dialog().getByRole('slider', { name: 'Loudest volume on headphones' })).toHaveAttribute('aria-valuenow', '45');
  await expect(app.dialog().getByRole('slider', { name: 'Loudest volume on speakers' })).toHaveAttribute('aria-valuenow', '70');
});

type Item = { id: string; name: string };

/** From a device's menu and window, a child's card and the quick actions: once, never over the limit. */
test('a parent sets the volume once, up to what the rules allow', async ({ app, page }) => {
  const sent: { device: string; body: unknown }[] = [];
  await page.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    sent.push({ device: route.request().url().split('/').at(-2)!, body: route.request().postDataJSON() });
    return route.fulfill({ status: 201, json: { id: 'x', status: 'sent' } });
  });
  await page.goto('/dashboard');
  const children = (await app.api('GET', '/children')) as Item[];
  const tablet = ((await app.api('GET', '/devices')) as Item[]).find((d) => d.name === 'Kitchen tablet')!;
  const alex = children.find((c) => c.name === 'Alex')!;
  const now = { childId: alex.id, state: 'unlimited', reportedAt: new Date().toISOString(), volumeMax: 40, headphones: true };
  await page.route('**/api/v1/live', async (route) => {
    const r = await route.fetch();
    const live = await r.json();
    for (const d of live.devices) Object.assign(d, d.id === tablet.id ? { connection: 'online', now } : { connection: 'asleep' });
    await route.fulfill({ response: r, json: live });
  });
  await page.route(`**/api/v1/devices/${tablet.id}/status`, async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), now } });
  });
  const set = async (percent: string, shown = percent) => {
    const number = app.dialog().getByRole('textbox', { name: 'Volume' });
    await expect(app.dialog().getByText('The rules allow up to 40 % on headphones.')).toBeVisible();
    await number.fill(percent);
    await number.blur();
    await expect(app.dialog().getByRole('slider', { name: 'Volume' })).toHaveAttribute('aria-valuenow', shown);
    await app.dialog().getByRole('button', { name: 'Set', exact: true }).click();
    await expect.poll(() => sent.splice(0)).toEqual([{ device: tablet.id, body: { kind: 'set_volume', payload: { percent: Number(shown) } } }]);
  };

  await page.reload();
  await page.getByRole('button', { name: 'Volume', exact: true }).and(page.locator(':enabled')).click();
  await page.waitForTimeout(300);
  await page.screenshot({ path: 'test-results/volume-once.png' });
  // The slider ends at the limit too.
  await app.dialog().getByRole('slider', { name: 'Volume' }).press('End');
  await expect(app.dialog().getByRole('textbox', { name: 'Volume' })).toHaveValue('40 %');
  await set('0');
  await expect(page.getByText('Alex (Kitchen tablet): Sent to the device')).toBeVisible();

  const quick = page.getByRole('region', { name: 'Quick actions' });
  await expect(quick.getByRole('button', { name: 'Set the volume' })).toBeDisabled();
  await quick.locator('label', { hasText: 'All' }).click();
  await page.screenshot({ path: 'test-results/volume-dashboard.png', fullPage: true });
  await quick.getByRole('button', { name: 'Set the volume' }).click();
  await expect(app.dialog().getByText(/nothing changes for them: .*Sam/)).toBeVisible();
  await set('25');

  await page.goto('/devices');
  await page.getByRole('row', { name: /Kitchen tablet/ }).getByRole('button', { name: 'More' }).click();
  await page.getByRole('menuitem', { name: 'Set the volume' }).click();
  await set('10');

  await page.getByRole('row', { name: /Kitchen tablet/ }).getByText('Kitchen tablet').first().click();
  await app.tab('Actions');
  await set('35');
  await page.screenshot({ path: 'test-results/volume-window.png' });
});
