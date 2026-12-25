import { readFileSync } from 'node:fs';
import { expect, test } from './app';

/** The live screen against a device played by the test. */
test('live control: one steady session, keyboard, special keys and text', async ({ app, page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const picture = readFileSync(new URL('../../docs/guide/images/device-screen.webp', import.meta.url));
  const commands: string[] = [];
  const input: Record<string, unknown>[] = [];
  let frames = 0;
  let broken = false;
  let gone = false;
  let asked = 0;
  await page.routeWebSocket('**/api/v1/ws', () => {}); // what tests beside this one do stays out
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
  const requests: string[] = [];
  let sockets = 0;
  await page.routeWebSocket('**/api/v1/devices/*/live/ws', (ws) => {
    sockets++;
    let ahead = 2;
    const timer = setInterval(() => {
      if (gone || !ahead) return;
      ahead--;
      frames++;
      ws.send(broken ? Buffer.from('half a pic') : picture);
    }, 100);
    ws.onMessage((m) => {
      const { type, data } = JSON.parse(String(m)) as { type: string; data: Record<string, unknown> };
      if (type === 'next') ahead++;
      else input.push(data);
    });
    ws.onClose(() => clearInterval(timer));
  });
  page.on('request', (r) => { if (r.url().endsWith('/api/v1/me')) asked++; if (/\/live(\/|\?|$)/.test(new URL(r.url()).pathname.replace('/api/v1/live', ''))) requests.push(r.url()); });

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
  await expect.poll(() => frames, { timeout: 10_000 }).toBeGreaterThan(before + 10);
  await expect(page.getByText(/\d+ pictures a second/)).toBeVisible();
  expect(asked).toBe(0);
  // One connection carries them all.
  expect(sockets).toBe(1);
  expect(requests).toEqual([]);
  expect(commands).toEqual(['start_live_share']);
  // A broken picture doesn't take the place of the last good one.
  broken = true;
  const then = frames;
  await expect.poll(() => frames).toBeGreaterThan(then + 1);
  expect(await drawn()).toBe(true);
  broken = false;

  // The mouse wheel goes along as steps, several of them in one message.
  await screen.hover();
  await page.mouse.wheel(0, 300);
  await expect.poll(() => input.map((i) => [i.kind, i.notches])).toEqual([['scroll', 3]]);
  input.length = 0;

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
  if (process.env.SHOT) await app.dialog().screenshot({ path: `${process.env.SHOT}.png` });

  // A device that stopped sending is asked to start again, once.
  gone = true;
  await expect(page.getByText('The device stopped sending')).toBeVisible({ timeout: 15_000 });
  await expect.poll(() => commands, { timeout: 25_000 }).toEqual(['start_live_share', 'start_live_share']);
  gone = false;
  await expect(page.getByText(/pictures? a second/)).toBeVisible();

  await app.button('Disconnect').click();
  await expect.poll(() => commands).toEqual(['start_live_share', 'start_live_share', 'stop_live_share']);
});

/** The live screen in its own tab: as large as the window allows, whichever way the device is held. */
test('live screen in a tab of its own follows the window and the device', async ({ app, page, context }) => {
  const draw = (w: number, h: number) => page.evaluate(([w, h]) => {
    const c = document.createElement('canvas');
    c.width = w!; c.height = h!;
    const g = c.getContext('2d')!;
    g.fillStyle = '#246'; g.fillRect(0, 0, w!, h!);
    g.fillStyle = '#fff'; g.font = '64px sans-serif'; g.fillText(`${w} x ${h}`, 60, 120);
    return c.toDataURL('image/jpeg').split(',')[1]!;
  }, [w, h]);
  const wide = Buffer.from(await draw(1280, 800), 'base64');
  const tall = Buffer.from(await draw(800, 1280), 'base64');
  let picture = wide;
  const commands: string[] = [];
  await context.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    commands.push((route.request().postDataJSON() as { kind: string }).kind);
    return route.fulfill({ status: 201, json: { id: 'x', status: 'done' } });
  });
  await context.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  const input: unknown[] = [];
  await context.routeWebSocket('**/api/v1/devices/*/live/ws', (ws) => {
    const timer = setInterval(() => ws.send(picture), 100);
    ws.onMessage((m) => { const { type, data } = JSON.parse(String(m)) as { type: string; data: unknown }; if (type === 'input') input.push(data); });
    ws.onClose(() => clearInterval(timer));
  });
  await page.goto('/devices');
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  await app.tab('Screen');
  await app.button('Watch and control').click();
  const [tab] = await Promise.all([context.waitForEvent('page'), app.button('Open in new tab').click()]);
  await expect(app.button('Watch and control')).toBeVisible();

  const img = tab.getByAltText('Live screen');
  const bar = tab.getByRole('toolbar');
  const looks = async (w: number, h: number, where: 'vertical' | 'horizontal') => {
    await expect.poll(async () => { const b = await img.boundingBox(); return b && [Math.round(b.width), Math.round(b.height)]; }).toEqual([w, h]);
    await expect(bar).toHaveAttribute('aria-orientation', where);
    expect(await tab.evaluate(() => document.documentElement.scrollWidth <= innerWidth && document.documentElement.scrollHeight <= innerHeight)).toBe(true);
  };
  await tab.setViewportSize({ width: 1440, height: 948 });
  await looks(1440, 900, 'horizontal');
  if (process.env.SHOT) await tab.screenshot({ path: `${process.env.SHOT}-wide.png` });
  await tab.setViewportSize({ width: 1700, height: 900 });
  await looks(1440, 900, 'vertical');
  // The device is turned.
  picture = tall;
  await looks(562, 900, 'vertical');
  if (process.env.SHOT) await tab.screenshot({ path: `${process.env.SHOT}-tall.png` });

  await tab.getByRole('textbox', { name: 'Device screen, takes mouse and keyboard' }).click();
  await expect.poll(() => input).toEqual([{ kind: 'tap', x: expect.closeTo(0.5, 1), y: expect.closeTo(0.5, 1) }]);
  await bar.getByRole('button', { name: 'Home' }).click();
  await expect.poll(() => input.at(-1)).toEqual({ kind: 'home' });
  // The window handed its session over instead of ending it; closing the tab does end it.
  expect(commands).toEqual(['start_live_share', 'start_live_share']);
  await bar.getByRole('button', { name: 'Disconnect' }).click();
  await expect(tab.getByText('The live view has ended.')).toBeVisible();
  await expect.poll(() => commands.at(-1)).toBe('stop_live_share');
});
