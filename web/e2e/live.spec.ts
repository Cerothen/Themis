import { readFileSync } from 'node:fs';
import type { WebSocketRoute } from '@playwright/test';
import { expect, test } from './app';

interface Start { control: boolean; pause?: boolean; sound?: boolean; viewer?: string }

/** Plays the server's part in who is in control: whoever asks gets it. */
function room() {
  const all = new Set<WebSocketRoute>();
  const now = { type: 'state', viewers: 1, controller: '', mine: false, paused: false };
  const say = () => all.forEach((ws) => ws.send(JSON.stringify(now)));
  return {
    join: (ws: WebSocketRoute) => { all.clear(); all.add(ws); say(); },
    /** Returns what was asked for without the name that the page made up for itself. */
    start: (p: Start) => {
      const { control, pause } = p;
      Object.assign(now, { mine: control, controller: control ? 'Demo parent' : '', paused: control && (pause ?? now.paused) });
      say();
      const asked = { ...p };
      expect(asked.viewer).toMatch(/^[\d-]+$/);
      delete asked.viewer;
      return asked;
    },
  };
}

/** The live screen against a device played by the test. */
test('live control: one steady session, keyboard, special keys and text', async ({ app, page: admin, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  const picture = readFileSync(new URL('../../docs/guide/images/device-screen.webp', import.meta.url));
  const live = room();
  const commands: string[] = [];
  const input: Record<string, unknown>[] = [];
  let frames = 0;
  let broken = false;
  let gone = false;
  let asked = 0;
  await context.routeWebSocket('**/api/v1/ws', () => {}); // what tests beside this one do stays out
  await context.route('**/api/v1/devices/*/status', async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), os: 'windows' } });
  });
  await context.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    const { kind, payload } = route.request().postDataJSON() as { kind: string; payload: Start };
    commands.push(kind);
    if (kind === 'start_live_share') live.start(payload);
    return route.fulfill({ status: 201, json: { id: 'x', status: 'sent' } });
  });
  await context.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  const requests: string[] = [];
  let sockets = 0;
  await context.routeWebSocket('**/api/v1/devices/*/live/ws*', (ws) => {
    sockets++;
    live.join(ws);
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

  await admin.goto('/devices');
  await admin.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  await app.tab('Screen');
  const opened = context.waitForEvent('page');
  await app.button('Open the screen').click();
  // The window itself never shows the screen.
  await expect(admin.getByRole('dialog').getByRole('img', { name: 'Live screen' })).toHaveCount(0);
  const page = await opened;
  page.on('request', (r) => { if (r.url().endsWith('/api/v1/me')) asked++; if (/\/live(\/|\?|$)/.test(new URL(r.url()).pathname.replace('/api/v1/live', ''))) requests.push(r.url()); });
  const button = (name: string) => page.getByRole('button', { name });
  const screen = page.getByRole('textbox', { name: 'Device screen, takes mouse and keyboard' });
  // It opens for watching only.
  await expect(page.getByRole('switch', { name: 'View only' })).toBeChecked();
  await expect(screen).toHaveCount(0);
  await page.getByRole('toolbar').getByText('View only').click();
  await expect(screen).toBeFocused();
  const drawn = () => page.getByRole('img', { name: 'Live screen' }).locator('canvas').evaluate((c: HTMLCanvasElement) => new Set(c.getContext('2d')!.getImageData(0, 0, c.width, c.height).data).size > 10);

  // Pictures alone make the app ask for nothing else, and the session is never started anew.
  asked = 0;
  const before = frames;
  await expect.poll(() => frames, { timeout: 10_000 }).toBeGreaterThan(before + 10);
  await expect(page.getByTitle(/\d+ pictures a second/)).toBeVisible();
  expect(asked).toBe(0);
  // One connection carries them all.
  expect(sockets).toBe(1);
  expect(requests).toEqual([]);
  expect(commands).toEqual(['start_live_share', 'start_live_share']);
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
  await button('Special keys').click();
  await page.getByRole('menuitem', { name: 'Ctrl + Alt + Del' }).click();
  await button('Special keys').click();
  await page.getByText('Shift', { exact: true }).click();
  await button('F5').click();
  await expect.poll(() => input).toEqual([{ kind: 'key', key: 'delete', mods: ['ctrl', 'alt'] }, { kind: 'key', key: 'f5', mods: ['shift'] }]);
  await page.keyboard.press('Escape');

  input.length = 0;
  await button('Text to type').click();
  await page.getByRole('textbox', { name: 'Text to type' }).fill('two\nlines');
  await page.getByRole('button', { name: 'Send', exact: true }).click();
  await expect.poll(() => input).toEqual([{ kind: 'text', text: 'two\nlines' }]);
  await expect(page.getByRole('textbox', { name: 'Text to type' })).toHaveValue('');
  await page.keyboard.press('Escape');

  // A device that stopped sending is asked to start again, once.
  gone = true;
  await expect(page.getByTitle(/The device stopped sending/)).toBeVisible({ timeout: 15_000 });
  await expect.poll(() => commands, { timeout: 25_000 }).toEqual(['start_live_share', 'start_live_share', 'start_live_share']);
  gone = false;
  await expect(page.getByTitle(/pictures? a second/)).toBeVisible();

  await button('Disconnect').click();
  await expect.poll(() => commands).toEqual(['start_live_share', 'start_live_share', 'start_live_share', 'stop_live_share']);
});

/** After a whole picture only changed tiles come. One that can't be read costs a whole picture, not a wrong one. */
test('live screen puts changed tiles together', async ({ app: { page }, context }) => {
  // Two tiles of a 640 x 400 picture: number 12, in the second row, and 76, the last one, which is cut off.
  const [whole, sheet] = (await page.evaluate(() => {
    const draw = (w: number, h: number, colours: string[]) => {
      const c = document.createElement('canvas');
      Object.assign(c, { width: w, height: h });
      const g = c.getContext('2d')!;
      colours.forEach((f, i) => { g.fillStyle = f; g.fillRect((i * w) / colours.length, 0, w, h); });
      return c.toDataURL('image/jpeg', 0.95).split(',')[1]!;
    };
    return [draw(640, 400, ['#246']), draw(128, 64, ['#e11', '#1c1'])];
  })).map((s) => Buffer.from(s, 'base64')) as [Buffer, Buffer];
  const head = Buffer.alloc(16);
  head.write('TIL1');
  head.writeUInt16LE(640, 12);
  head.writeUInt16LE(400, 14);
  const size = Buffer.alloc(4);
  size.writeUInt32LE(sheet.length);
  const part = Buffer.concat([Buffer.from([2, 0, 12, 0, 76, 0]), size, sheet]);
  const live = room();
  let socket: WebSocketRoute | undefined;
  const said: unknown[] = [];
  await context.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    const { kind, payload } = route.request().postDataJSON() as { kind: string; payload: Start };
    if (kind === 'start_live_share') live.start(payload);
    return route.fulfill({ status: 201, json: { id: 'x', status: 'done' } });
  });
  await context.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  await context.routeWebSocket('**/api/v1/devices/*/live/ws*', (ws) => {
    expect(ws.url()).toContain('tiles=1');
    socket = ws;
    live.join(ws);
    ws.onMessage((m) => said.push(JSON.parse(String(m))));
  });
  const { id } = await page.evaluate(async () => ((await (await fetch('/api/v1/devices')).json()) as { id: string }[])[0]);
  await page.goto(`/screen/${id}`);
  await expect.poll(() => !!socket).toBe(true);
  const screen = page.getByRole('img', { name: 'Live screen' }).locator('canvas');
  /** Which of red, green and blue is strongest at some places. */
  const colours = (...at: [number, number][]) => screen.evaluate((c: HTMLCanvasElement, at) => at.map(([x, y]) => {
    const [r, g, b] = c.getContext('2d')!.getImageData(x, y, 1, 1).data as unknown as [number, number, number];
    return r > 180 ? 'red' : g > 150 ? 'green' : b > 80 ? 'blue' : `${r} ${g} ${b}`;
  }), at);
  const last = async (n: number, answer: unknown) => { await expect.poll(() => said.length).toBe(n); expect(said.at(-1)).toEqual(answer); };

  socket!.send(Buffer.concat([head, part])); // nothing that it could belong to
  await last(1, { type: 'next', whole: true });
  await expect(screen).toHaveCount(0);
  socket!.send(whole);
  await last(2, { type: 'next' });
  expect(await colours([62, 62], [639, 399])).toEqual(['blue', 'blue']);
  socket!.send(Buffer.concat([head, part]));
  await last(3, { type: 'next' });
  const [inside, outside]: [number, number][][] = [[[61, 61], [118, 118], [601, 361], [639, 399]], [[58, 90], [122, 90], [90, 58], [90, 122], [598, 380], [620, 358]]];
  expect(await colours(...inside)).toEqual(['red', 'red', 'green', 'green']);
  expect(await colours(...outside)).toEqual(Array(6).fill('blue'));
  // Control draws the page anew around the picture, which stays.
  await page.getByRole('toolbar').getByText('View only').click();
  await expect(page.getByRole('textbox', { name: 'Device screen, takes mouse and keyboard' })).toBeVisible();
  expect(await colours(...inside)).toEqual(['red', 'red', 'green', 'green']);
  const now = said.length;
  socket!.send(head); // nothing changed
  await last(now + 1, { type: 'next' });
  socket!.send(Buffer.concat([head, part]).subarray(0, -20));
  await last(now + 2, { type: 'next', whole: true });
  // Late, or after a gap: a whole picture and what changed since, in one.
  size.writeUInt32LE(whole.length);
  socket!.send(Buffer.concat([head, Buffer.from([0, 0]), size, whole, part]));
  await last(now + 3, { type: 'next' });
  expect(await colours(...inside, ...outside)).toEqual(['red', 'red', 'green', 'green', ...Array<string>(6).fill('blue')]);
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
  const controls: unknown[] = [];
  const live = room();
  await context.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    const { kind, payload } = route.request().postDataJSON() as { kind: string; payload: Start };
    commands.push(kind);
    if (kind === 'start_live_share') controls.push(live.start(payload).control);
    return route.fulfill({ status: 201, json: { id: 'x', status: 'done' } });
  });
  await context.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  const input: unknown[] = [];
  await context.routeWebSocket('**/api/v1/devices/*/live/ws*', (ws) => {
    live.join(ws);
    const timer = setInterval(() => ws.send(picture), 100);
    ws.onMessage((m) => { const { type, data } = JSON.parse(String(m)) as { type: string; data: unknown }; if (type === 'input') input.push(data); });
    ws.onClose(() => clearInterval(timer));
  });
  await page.goto('/devices');
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
  await app.tab('Screen');
  const [tab] = await Promise.all([context.waitForEvent('page'), app.button('Open the screen').click()]);

  const img = tab.getByRole('img', { name: 'Live screen' });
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

  // It opens for watching only, and the switch gives and takes control within the same session.
  const viewOnly = bar.getByRole('switch', { name: 'View only' });
  await expect(viewOnly).toBeChecked();
  await expect(tab.getByRole('textbox')).toHaveCount(0);
  await bar.getByText('View only').click();
  await tab.getByRole('textbox', { name: 'Device screen, takes mouse and keyboard' }).click();
  await expect.poll(() => input).toEqual([{ kind: 'tap', x: expect.closeTo(0.5, 1), y: expect.closeTo(0.5, 1) }]);
  await bar.getByRole('button', { name: 'Home' }).click();
  await expect.poll(() => input.at(-1)).toEqual({ kind: 'home' });
  // Loading the page again keeps what was chosen.
  await expect(viewOnly).not.toBeChecked();
  await bar.getByText('View only').click();
  await expect(viewOnly).toBeChecked();
  await expect(tab.getByRole('textbox')).toHaveCount(0);
  await expect(bar.getByRole('button', { name: 'Home' })).toHaveCount(0);
  await expect.poll(() => controls).toEqual([false, true, false]);
  expect(commands).toEqual(['start_live_share', 'start_live_share', 'start_live_share']);
  if (process.env.SHOT) await tab.screenshot({ path: `${process.env.SHOT}-view.png` });
  await tab.reload();
  await expect(viewOnly).toBeChecked();
  await expect.poll(() => controls).toEqual([false, true, false, false]);
  await bar.getByText('View only').click();
  await expect(tab.getByRole('textbox', { name: 'Device screen, takes mouse and keyboard' })).toBeFocused();
  await expect.poll(() => controls.at(-1)).toBe(true);
  await bar.getByRole('button', { name: 'Disconnect' }).click();
  await expect(tab.getByText('The live view has ended.')).toBeVisible();
  await expect.poll(() => commands.at(-1)).toBe('stop_live_share');
});

/** Sound is off until the button is pressed, and the button says why there is none. */
test('live screen with sound', async ({ app, page, context }) => {
  await expect(app.page.getByRole('main')).toBeVisible();
  const picture = readFileSync(new URL('../../docs/guide/images/device-screen.webp', import.meta.url));
  const live = room();
  const starts: unknown[] = [];
  const told: unknown[] = [];
  let sound: { feature: string; available: boolean; reason?: string } | undefined = { feature: 'screen.live_sound', available: true };
  let silent = false;
  await context.route('**/api/v1/devices/*/status', async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), capabilities: sound ? [sound] : [] } });
  });
  await context.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    const { kind, payload } = route.request().postDataJSON() as { kind: string; payload: Start };
    if (kind === 'start_live_share') starts.push(live.start(payload));
    return route.fulfill({ status: 201, json: { id: 'x', status: 'done' } });
  });
  await context.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  await context.routeWebSocket('**/api/v1/devices/*/live/ws*', (ws) => {
    let on = false;
    live.join(ws);
    const pcm = Buffer.alloc(8 + 4800);
    pcm.write('SND1');
    pcm.writeUInt32LE(24000, 4);
    for (let i = 0; i < 2400; i++) pcm.writeInt16LE(Math.round(9000 * Math.sin((2 * Math.PI * 440 * i) / 24000)), 8 + 2 * i);
    const timer = setInterval(() => { ws.send(picture); if (on && !silent) ws.send(pcm); }, 100);
    ws.onMessage((m) => { const v = JSON.parse(String(m)) as { type: string; on: boolean }; if (v.type === 'sound') { on = v.on; told.push(v.on); } });
    ws.onClose(() => clearInterval(timer));
  });
  // Counts what the browser is given to play.
  await context.addInitScript(() => {
    const start = AudioBufferSourceNode.prototype.start;
    const w = window as unknown as { played: number };
    w.played = 0;
    AudioBufferSourceNode.prototype.start = function (...a: Parameters<typeof start>) { if (this.buffer!.getChannelData(0).some((v) => v > 0.2)) w.played++; return start.apply(this, a); };
  });
  const played = (p = tab) => p.evaluate(() => (window as unknown as { played: number }).played);
  await page.goto('/devices');
  await page.locator('tbody tr').first().getByRole('button', { name: 'More actions' }).click();
  const [tab] = await Promise.all([context.waitForEvent('page'), page.getByRole('menuitem', { name: 'Open the screen' }).click()]);
  const button = (name: string) => tab.getByRole('button', { name });
  await expect(tab.getByRole('img', { name: 'Live screen' })).toBeVisible();
  expect(starts).toEqual([{ control: false }]);
  await tab.getByRole('toolbar').getByText('View only').click();
  await expect.poll(() => starts).toEqual([{ control: false }, { control: true }]);
  await button('Turn sound on').click();
  await expect.poll(() => starts.at(-1)).toEqual({ control: true, sound: true });
  await expect.poll(() => played()).toBeGreaterThan(5);
  await tab.getByRole('toolbar').getByText('View only').click();
  await expect.poll(() => starts.at(-1)).toEqual({ control: false, sound: true });
  if (process.env.SHOT) await tab.screenshot({ path: `${process.env.SHOT}-sound.png` });
  silent = true;
  await expect(tab.getByTitle('The device sends no sound at the moment.')).toBeVisible({ timeout: 15_000 });
  await button('Turn sound off').click();
  await expect.poll(() => starts.at(-1)).toEqual({ control: false, sound: false });
  expect(told).toEqual([true, false]);
  sound = { feature: 'screen.live_sound', available: false, reason: 'needs Android 10' };
  await tab.reload();
  await expect(tab.getByTitle('No sound here: needs Android 10')).toHaveAttribute('aria-disabled', 'true');
  sound = undefined;
  await tab.reload();
  await expect(tab.getByTitle('Sound needs a newer version of the app on this device.')).toBeVisible();
});

/** The rules are paused from the live screen, after a question, and only for as long as it is in control. */
test('pausing the rules while in control', async ({ app: { page }, context }) => {
  const live = room();
  const starts: unknown[] = [];
  let has: { feature: string; available: boolean }[] = [{ feature: 'screen.live_pause', available: true }];
  await context.route('**/api/v1/devices/*/status', async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), capabilities: has } });
  });
  await context.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    const { kind, payload } = route.request().postDataJSON() as { kind: string; payload: Start };
    starts.push(kind === 'start_live_share' ? live.start(payload) : kind);
    return route.fulfill({ status: 201, json: { id: 'x', status: 'done' } });
  });
  await context.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  await context.routeWebSocket('**/api/v1/devices/*/live/ws*', live.join);
  const { id } = await page.evaluate(async () => ((await (await fetch('/api/v1/devices')).json()) as { id: string }[])[0]);
  await page.goto(`/screen/${id}`);
  const bar = page.getByRole('toolbar');
  const button = (name: string) => bar.getByRole('button', { name });
  await expect(bar.getByRole('switch', { name: 'View only' })).toBeChecked();
  await expect(button('Pause the rules')).toHaveCount(0);
  await bar.getByText('View only').click();
  await button('Pause the rules').click();
  if (process.env.SHOT) { await page.waitForTimeout(400); await page.screenshot({ path: `${process.env.SHOT}-pause.png` }); }
  await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect(starts).toEqual([{ control: false }, { control: true }]);
  await button('Pause the rules').click();
  await page.getByRole('dialog').getByRole('button', { name: 'Pause the rules' }).click();
  await expect(button('Turn rules back on')).toBeVisible();
  expect(starts.at(-1)).toEqual({ control: true, pause: true });
  await button('Turn rules back on').click();
  await expect.poll(() => starts.at(-1)).toEqual({ control: true, pause: false });
  // Giving control up ends it, and taking control again doesn't bring it back.
  await button('Pause the rules').click();
  await page.getByRole('dialog').getByRole('button', { name: 'Pause the rules' }).click();
  await expect(button('Turn rules back on')).toBeVisible();
  await bar.getByText('View only').click();
  await expect.poll(() => starts.at(-1)).toEqual({ control: false });
  await bar.getByText('View only').click();
  await expect(button('Pause the rules')).toBeVisible();
  await expect.poll(() => starts.at(-1)).toEqual({ control: true });
  await button('Disconnect').click();
  await expect.poll(() => starts.at(-1)).toBe('stop_live_share');
  has = [];
  await page.reload();
  await expect(bar.getByTitle('Pausing the rules here needs a newer version of the app on this device.')).toHaveAttribute('aria-disabled', 'true');
});

/** One window at a time is in control, against the real server; another one is asked before it takes that over. */
test('one is in control, the others watch', async ({ app: { page }, context }) => {
  const { id } = await page.evaluate(async () => ((await (await fetch('/api/v1/devices')).json()) as { id: string }[])[0]);
  const other = await context.newPage();
  const at = (p: typeof page) => ({
    bar: p.getByRole('toolbar'),
    status: (text: string) => expect(p.getByRole('toolbar').getByRole('status', { name: text })).toBeVisible(),
    viewOnly: p.getByRole('switch', { name: 'View only' }),
  });
  const [a, b] = [at(page), at(other)];
  await page.goto(`/screen/${id}`);
  await a.status('Viewers: 1.');
  await a.bar.getByText('View only').click();
  await a.status('Viewers: 1. You are in control.');
  await expect(a.bar.getByRole('button', { name: 'Home' })).toBeVisible();
  await other.goto(`/screen/${id}`);
  await b.status('Viewers: 2. Demo parent is in control.');
  await a.status('Viewers: 2. You are in control.');
  await b.bar.getByText('View only').click();
  if (process.env.SHOT) { await other.waitForTimeout(400); await other.screenshot({ path: `${process.env.SHOT}-take.png` }); }
  await other.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click();
  await expect(b.viewOnly).toBeChecked();
  await a.status('Viewers: 2. You are in control.');
  await b.bar.getByText('View only').click();
  await other.getByRole('dialog').getByRole('button', { name: 'Take over' }).click();
  await b.status('Viewers: 2. You are in control.');
  await expect(page.getByText('Demo parent has taken over control. You can still watch.')).toBeVisible();
  await expect(a.viewOnly).toBeChecked();
  await expect(a.bar.getByRole('button', { name: 'Home' })).toHaveCount(0);
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-taken.png` });
  // Loading the page again keeps control, and closing the tab gives it up.
  await other.reload();
  await b.status('Viewers: 2. You are in control.');
  await other.close({ runBeforeUnload: true });
  await a.status('Viewers: 1.');
  await a.bar.getByText('View only').click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await a.status('Viewers: 1. You are in control.');
});

/** Somebody is on the device who can't be controlled: the screen is shown all the same. */
test('live screen falls back to view only', async ({ app, page, context, allow }) => {
  allow.push(/^409 POST .*\/commands$/);
  const controls: unknown[] = [];
  await context.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    const { payload } = route.request().postDataJSON() as { payload?: { control: boolean } };
    if (payload) controls.push(payload.control);
    return payload?.control ? route.fulfill({ status: 409, json: { detail: 'switch_user' } }) : route.fulfill({ status: 201, json: { id: 'x', status: 'done' } });
  });
  await context.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  await context.routeWebSocket('**/api/v1/devices/*/live/ws*', () => {});
  await page.goto('/devices');
  await page.locator('tbody tr').first().getByRole('button', { name: 'More actions' }).click();
  const [tab] = await Promise.all([context.waitForEvent('page'), page.getByRole('menuitem', { name: 'Open the screen' }).click()]);
  await expect.poll(() => controls).toEqual([false]);
  await tab.getByRole('toolbar').getByText('View only').click();
  await expect.poll(() => controls).toEqual([false, true, false]);
  await expect(tab.getByRole('switch', { name: 'View only' })).toBeChecked();
  await expect(app.dialog()).toHaveCount(0);
});

/** The ⋯ menu of the list acts on its own row. */
test('the list of devices has the common actions', async ({ app, page }) => {
  const sent: { url: string; body: unknown }[] = [];
  await page.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    sent.push({ url: route.request().url(), body: route.request().postDataJSON() });
    return route.fulfill({ status: 201, json: { id: 'x', status: 'sent' } });
  });
  await page.goto('/devices');
  const { id } = ((await app.api('GET', '/devices')) as { id: string; name: string }[]).find((d) => d.name === 'Kitchen tablet')!;
  const menu = async () => page.getByRole('row', { name: /Kitchen tablet/ }).getByRole('button', { name: 'More actions' }).click();
  await menu();
  for (const name of ['Open the screen', 'Wake', 'Sync', 'Locate', 'Turn rules back on']) await expect(page.getByRole('menuitem', { name })).toBeVisible();
  if (process.env.SHOT) { await page.waitForTimeout(400); await page.screenshot({ path: `${process.env.SHOT}-menu.png` }); }
  await page.getByRole('menuitem', { name: 'Ring', exact: true }).click();
  await expect(page.getByText('Sent to the device')).toBeVisible();
  await menu();
  await page.getByRole('menuitem', { name: 'Pause the rules (15m)' }).click();
  await expect.poll(() => sent.map((s) => s.body)).toEqual([{ kind: 'ring' }, { kind: 'pause_restrictions', payload: { minutes: 15 } }]);
  expect(sent.every((s) => s.url.includes(id))).toBe(true);
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

/** Without a picture the page says why, and it goes on by itself once the screen is on. */
test('live screen says that the screen is off or the device not connected', async ({ app: { page }, context }) => {
  const picture = readFileSync(new URL('../../docs/guide/images/device-screen.webp', import.meta.url));
  const live = room();
  const starts: unknown[] = [];
  let status: Record<string, unknown> = { connection: 'offline', state: 'quiet' };
  let events: WebSocketRoute | undefined;
  let socket: WebSocketRoute | undefined;
  await context.routeWebSocket('**/api/v1/ws', (ws) => { events = ws; });
  const changed = (s: typeof status) => { status = s; events!.send('{"type":"now.changed"}'); };
  await context.route('**/api/v1/devices/*/status', async (route) => {
    const r = await route.fetch();
    await route.fulfill({ response: r, json: { ...(await r.json()), os: 'android', now: undefined, ...status } });
  });
  await context.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.continue();
    const { kind, payload } = route.request().postDataJSON() as { kind: string; payload: Start };
    starts.push(kind === 'start_live_share' ? live.start(payload) : kind);
    return route.fulfill({ status: 201, json: { id: 'x', status: 'done' } });
  });
  await context.route('**/api/v1/devices/*/commands/x', (route) => route.fulfill({ json: { id: 'x', status: 'done' } }));
  await context.routeWebSocket('**/api/v1/devices/*/live/ws*', (ws) => { socket = ws; live.join(ws); });
  const { id } = await page.evaluate(async () => ((await (await fetch('/api/v1/devices')).json()) as { id: string }[])[0]);
  await page.goto(`/screen/${id}`);
  const says = (title: string) => page.getByRole('status', { name: title });
  const viewOnly = page.getByRole('toolbar').getByText('View only');
  await expect(says('The device isn’t connected')).toContainText('It may be asleep, switched off or without internet.');
  changed({ connection: 'asleep', state: 'waking' });
  await expect(says('The device isn’t connected')).toContainText('Waking it.');
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-away.png` });

  // It is back, with its screen off: whoever only watches leaves it so.
  changed({ connection: 'online', state: 'awake', now: { state: 'screen_off' } });
  await expect(says('The screen is off')).toContainText('Switch “View only” off to turn it on');
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-off.png` });
  expect(starts).toEqual([{ control: false }]);
  await viewOnly.click();
  await expect(says('The screen is off')).toContainText('Turning it on…');
  await expect.poll(() => starts).toEqual([{ control: false }, { control: true }]);
  changed({ connection: 'online', state: 'awake', now: { state: 'no_rules' } });
  await expect(says('The screen is off')).toHaveCount(0);
  await expect.poll(() => starts).toEqual([{ control: false }, { control: true }, { control: true }]);
  socket!.send(picture);
  await expect(page.getByRole('img', { name: 'Live screen' })).toBeVisible();
  // The last picture stays below the note.
  await viewOnly.click();
  changed({ connection: 'online', state: 'awake', now: { state: 'screen_off' } });
  await expect(says('The screen is off')).toBeVisible();
  await expect(page.getByRole('img', { name: 'Live screen' })).toHaveCSS('opacity', '0.25');
  if (process.env.SHOT) await page.screenshot({ path: `${process.env.SHOT}-off2.png` });
});
