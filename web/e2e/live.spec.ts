import { readFileSync } from 'node:fs';
import type { WebSocketRoute } from '@playwright/test';
import { expect, test } from './app';

/** The live screen against a device played by the test. */
test('live control: one steady session, keyboard, special keys and text', async ({ app, page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const picture = readFileSync(new URL('../../docs/guide/images/device-screen.webp', import.meta.url));
  const commands: string[] = [];
  const input: Record<string, unknown>[] = [];
  let frames = 0;
  let broken = false;
  let asked = 0;
  let sockets: WebSocketRoute[] = [];
  await page.routeWebSocket('**/api/v1/ws', (ws) => { sockets.push(ws); });
  await page.route('**/api/v1/devices/*/status', async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), os: 'windows' } });
  });
  await page.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    commands.push((route.request().postDataJSON() as { kind: string }).kind);
    return route.fulfill({ status: 201, json: { id: 'x', status: 'sent' } });
  });
  await page.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  await page.route('**/api/v1/devices/*/live', (route) => {
    frames++;
    // A device says so for every picture it sends.
    for (const ws of sockets) ws.send(JSON.stringify({ type: 'live.frame', data: { seq: frames } }));
    return route.fulfill({ contentType: 'image/jpeg', body: broken ? Buffer.from('half a pic') : picture });
  });
  await page.route('**/api/v1/devices/*/live/input', (route) => {
    input.push(route.request().postDataJSON() as Record<string, unknown>);
    return route.fulfill({ status: 204 });
  });
  page.on('request', (r) => { if (r.url().endsWith('/api/v1/me')) asked++; });

  sockets = [];
  await page.goto('/devices');
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  await app.tab('Screen');
  await app.button('Watch and control').click();
  const screen = page.getByRole('textbox', { name: 'Device screen, takes mouse and keyboard' });
  await expect(screen).toBeFocused();
  const drawn = () => page.getByAltText('Live screen').evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth > 0);

  // Pictures alone make the app ask for nothing else, and the session is never started anew.
  asked = 0;
  const before = frames;
  await expect.poll(() => frames, { timeout: 10_000 }).toBeGreaterThan(before + 3);
  expect(asked).toBe(0);
  expect(commands).toEqual(['start_live_share']);
  // A broken picture doesn't take the place of the last good one.
  broken = true;
  const then = frames;
  await expect.poll(() => frames).toBeGreaterThan(then + 1);
  expect(await drawn()).toBe(true);
  broken = false;

  await page.keyboard.type('Hi é'); // é has no key on this keyboard, so the browser inserts it
  await expect.poll(() => input.map((i) => i.text).join('')).toBe('Hi é');
  input.length = 0;
  await page.keyboard.press('Escape'); // goes to the device; the window stays
  await page.keyboard.press('Control+Shift+ArrowLeft');
  await expect.poll(() => input).toEqual([{ kind: 'key', key: 'escape' }, { kind: 'key', key: 'left', mods: ['ctrl', 'shift'] }]);
  await expect(screen).toBeVisible();
  input.length = 0;
  await page.evaluate(() => navigator.clipboard.writeText('from the\nclipboard'));
  await page.keyboard.press('Control+V');
  await expect.poll(() => input).toEqual([{ kind: 'text', text: 'from the\nclipboard' }]);

  input.length = 0;
  await app.button('Special keys').click();
  await page.getByRole('menuitem', { name: 'Ctrl + Alt + Del' }).click();
  await app.button('Special keys').click();
  await page.getByText('Shift', { exact: true }).click();
  await app.button('F5').click();
  await expect.poll(() => input).toEqual([{ kind: 'key', key: 'delete', mods: ['ctrl', 'alt'] }, { kind: 'key', key: 'f5', mods: ['shift'] }]);
  await page.keyboard.press('Escape');

  input.length = 0;
  await page.getByRole('textbox', { name: 'Text to type' }).fill('two\nlines');
  await app.dialog().getByRole('button', { name: 'Send', exact: true }).click();
  await expect.poll(() => input).toEqual([{ kind: 'text', text: 'two\nlines' }]);
  await expect(page.getByRole('textbox', { name: 'Text to type' })).toHaveValue('');
  if (process.env.SHOT) await app.dialog().screenshot({ path: process.env.SHOT });

  await app.button('Disconnect').click();
  await expect.poll(() => commands).toEqual(['start_live_share', 'stop_live_share']);
});
