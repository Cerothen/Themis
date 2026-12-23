import { expect, test } from './app';

test('the web app can be installed, from the browser and from its own menu', async ({ app, page, context }) => {
  await page.goto('/dashboard');
  const cdp = await context.newCDPSession(page);
  // Test browsers have no lasting profile, which is the only thing that may stand in the way.
  await expect.poll(async () => (await cdp.send('Page.getInstallabilityErrors')).installabilityErrors.map((e) => e.errorId)).toEqual(['in-incognito']);
  const { data } = await cdp.send('Page.getAppManifest');
  for (const { src, type } of (JSON.parse(data!) as { icons: { src: string; type: string }[] }).icons) {
    expect((await page.request.get(src)).headers()['content-type']).toContain(type);
  }
  await app.button('Account').click();
  await page.getByRole('menuitem', { name: 'Install app' }).click();
  const hint = page.getByRole('alert').filter({ hasText: 'doesn’t offer it by itself' });
  await expect(hint).toBeVisible();
  await hint.getByRole('button').click();
  // Where the browser does offer it, its own question comes.
  await page.evaluate(() => window.dispatchEvent(Object.assign(new Event('beforeinstallprompt'), { prompt: () => { document.title = 'asked'; return Promise.resolve({ outcome: 'accepted' }); } })));
  await app.button('Account').click();
  await page.getByRole('menuitem', { name: 'Install app' }).click();
  await expect(page).toHaveTitle('asked');
});
