import { expect, test } from './app';

type Item = { id: string; name: string };

/** One message for several devices, and for several children on the device each is using. */
test('messages to ticked devices and children', async ({ app, page }) => {
  const sent: { device: string; body: unknown }[] = [];
  await page.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    sent.push({ device: route.request().url().split('/').at(-2)!, body: route.request().postDataJSON() });
    return route.fulfill({ status: 201, json: { id: 'x', status: 'sent' } });
  });
  await page.goto('/children');
  const children = (await app.api('GET', '/children')) as Item[];
  const tablet = ((await app.api('GET', '/devices')) as Item[]).find((d) => d.name === 'Kitchen tablet')!;
  const alex = children.find((c) => c.name === 'Alex')!;
  await page.route('**/api/v1/live', async (route) => {
    const r = await route.fetch();
    const live = await r.json();
    for (const d of live.devices) Object.assign(d, d.id === tablet.id ? { connection: 'online', now: { childId: alex.id, state: 'open', reportedAt: new Date().toISOString() } } : { connection: 'asleep' });
    await route.fulfill({ response: r, json: live });
  });
  const write = async (text: string) => {
    await app.dialog().getByRole('textbox', { name: 'Message' }).fill(text);
    await app.dialog().getByRole('button', { name: 'Send', exact: true }).click();
    await expect(page.getByRole('dialog')).toHaveCount(0);
  };

  for (const name of ['Alex', 'Sam']) await page.getByRole('row', { name: new RegExp(name) }).getByRole('checkbox').check();
  await app.button('Send a message').click();
  await expect(app.dialog().getByText('To: Alex (Kitchen tablet)')).toBeVisible();
  await expect(app.dialog().getByText(/they won’t get it: Sam$/)).toBeVisible();
  if (process.env.SHOT) { await page.waitForTimeout(400); await page.screenshot({ path: `${process.env.SHOT}-children.png` }); }
  await write('Dinner');
  await expect(page.getByText('Alex (Kitchen tablet): Sent to the device')).toBeVisible();
  expect(sent).toEqual([{ device: tablet.id, body: { kind: 'message', payload: { title: '', body: 'Dinner', fullScreen: false } } }]);

  // The dashboard's quick actions do the same for the children chosen there.
  sent.length = 0;
  await page.goto('/dashboard');
  const quick = page.getByRole('region', { name: 'Quick actions' });
  await expect(quick.getByRole('button', { name: 'Send a message' })).toBeDisabled();
  await quick.locator('label', { hasText: 'Alex' }).click();
  await quick.getByRole('button', { name: 'Send a message' }).click();
  await write('Shoes on');
  expect(sent.map((s) => s.device)).toEqual([tablet.id]);
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-quick.png` });

  // On a phone the cards have the tick boxes.
  sent.length = 0;
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/devices');
  await page.getByRole('checkbox', { name: 'Select' }).first().check();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-phone.png` });
  await app.button('Send a message').click();
  await expect(app.dialog().getByText('To: Kitchen tablet')).toBeVisible();
  await write('Bedtime');
  expect(sent.map((s) => s.device)).toEqual([tablet.id]);
});
