import { expect, test as base, type Page } from '@playwright/test';
import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';

interface Computer {
  url: string; kids: string[]; device: string;
  /** Gives the pretended computer, or the parent's side of the server, an order (cmd/preview). */
  order: (name: string, body?: object) => Promise<any>;
}

const start = async (args: string[], use: (c: Computer) => Promise<void>) => {
  const p = spawn(process.env.PREVIEW ?? '../build/preview', ['-server', process.env.THEMIS_SERVER ?? '../../../dist/themis', ...args], { stdio: ['ignore', 'pipe', 'inherit'] });
  const line = await new Promise<string>((done, fail) => { createInterface(p.stdout).once('line', done); p.once('exit', () => fail(new Error('the preview ended'))); });
  const { control, ...rest } = JSON.parse(line);
  const order = async (name: string, body: object = {}) => {
    const r = await fetch(`${control}/${name}`, { method: 'POST', body: JSON.stringify(body) });
    if (!r.ok) throw new Error(await r.text());
    return r.json();
  };
  await use({ ...rest, order });
  p.kill('SIGTERM');
  await new Promise((f) => p.once('exit', f));
};
const test = base.extend<{ pc: Computer; bare: Computer }>({
  pc: async ({}, use) => start([], use),
  bare: async ({}, use) => start(['-setup=false'], use),
});
const shot = (page: Page, name: string) => page.screenshot({ path: `test-results/shots/${name}.png` });
const OPEN = { 'time.outside_windows': 'unlimited', 'games.arcade': true, 'software.install_requests': true };

test('setting up by hand', async ({ page, bare }) => {
  const ticket = JSON.parse((await bare.order('server', { method: 'POST', path: '/enrollments', body: { os: 'windows' } })).qr);
  await page.goto(bare.url);
  await expect(page.getByRole('heading', { name: 'Connect this device' })).toBeVisible();
  await shot(page, 'setup');
  await page.getByLabel('Server address').fill(ticket.server);
  await page.getByLabel('Enrolment code').fill('wrong');
  await page.getByRole('button', { name: 'Connect' }).click();
  await expect(page.getByText('The server didn’t accept the code')).toBeVisible();
  await page.getByLabel('Enrolment code').fill(ticket.token);
  await page.getByLabel('Certificate fingerprint').fill(ticket.ca.toUpperCase().replace(/(..)(?=.)/g, '$1:'));
  await page.getByRole('button', { name: 'Connect' }).click();
  await expect(page.getByText('No child is set for this device')).toBeVisible();
});

test('home, asking, chores, the bank and what parents see', async ({ page, pc }) => {
  await pc.order('policy', { settings: OPEN });
  await pc.order('window', { mode: 'time_limited', minutes: 90, more: { allowBank: true, earningAllowed: false } });
  await page.goto(pc.url);
  await expect(page.getByRole('heading', { name: '1 h 30 min' })).toBeVisible();
  await expect(page.getByText('Kitchen tablet')).toBeVisible();
  await shot(page, 'home');
  for (const r of (await pc.order('server', { method: 'GET', path: '/requests' })).time) await pc.order('server', { method: 'POST', path: `/requests/time/${r.id}`, body: { approve: false } });
  await pc.order('command', { kind: 'sync' });
  await expect(page.getByText(/You asked for 20 minutes/)).toBeHidden();
  await page.getByRole('button', { name: 'Ask for more time' }).click();
  const why = page.getByPlaceholder('Why? (optional)');
  await expect(why).toBeVisible();
  await why.fill('One more level');
  await page.getByRole('button', { name: 'Ask a parent' }).click();
  await expect(page.getByText(/You asked for 15 minutes/)).toBeVisible();
  await expect.poll(async () => JSON.stringify((await pc.order('server', { method: 'GET', path: '/requests' })).time)).toContain('One more level');
  await page.getByRole('button', { name: 'Use banked time' }).click();
  await page.getByRole('slider').fill('5');
  await page.getByRole('button', { name: 'Use it' }).click();
  // It is part of the time left at once, though it is drawn only when the window's own time is used up.
  await expect(page.getByRole('heading', { name: /^1 h 3[45] min/ })).toBeVisible();
  await expect(page.getByText('5 min from your bank')).toBeVisible();
  await expect(page.getByText('Added to this session5 min')).toBeVisible();
  await shot(page, 'home-banked');
  await page.getByRole('button', { name: 'Put time back' }).click();
  await shot(page, 'bank');
  await page.getByRole('slider').last().fill('3');
  await page.getByRole('button', { name: 'Put it back' }).click();
  await expect(page.getByText('Added to this session2 min')).toBeVisible();
  await page.getByRole('button', { name: 'Put time back' }).click();
  await page.getByRole('button', { name: 'Put it back' }).click(); // all that is left of it
  await expect(page.getByRole('heading', { name: /^1 h (29|30) min$/ })).toBeVisible();
  await expect(page.getByText('Added to this session')).toBeHidden();
  await page.getByRole('button', { name: 'What parents can see' }).click();
  await expect(page.getByText('Apps used, when and for how long')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByText('Apps used, when and for how long')).toBeHidden();
});

test('time is up, a closed program and a message', async ({ page, pc }) => {
  await pc.order('policy', { settings: OPEN });
  await pc.order('window', { mode: 'no_access' });
  await pc.order('show', { app: 'minecraft.exe' });
  await page.goto(pc.url);
  await expect(page.getByRole('heading', { name: 'Apps aren’t allowed at this time.' })).toBeVisible();
  await expect(page.getByText('Your programs stay open')).toBeVisible();
  await shot(page, 'cover');
  await page.getByRole('button', { name: 'Lock', exact: true }).click();
  await page.getByRole('button', { name: 'Sign out of Windows' }).click();
  await expect.poll(() => pc.order('events')).toEqual(expect.arrayContaining(['lock', 'signout']));
  await pc.order('window');
  await expect(page.getByRole('heading', { name: 'No limit right now' })).toBeVisible();
  const g = await pc.order('server', { method: 'POST', path: '/software-groups', body: { name: 'Shooters', os: 'windows', packages: [{ packageName: 'shooter.exe' }] } });
  await pc.order('policy', { settings: OPEN, items: [{ kind: 'software', softwareGroupId: g.id, action: 'deny', limitMinutes: 0 }] });
  await pc.order('command', { kind: 'sync' });
  await expect(async () => {
    await pc.order('blocked', { app: 'shooter.exe' });
    await expect(page.getByRole('dialog', { name: 'shooter.exe was closed' })).toBeVisible({ timeout: 500 });
  }).toPass();
  await page.getByRole('button', { name: 'Ask for this app' }).click();
  await expect(page.getByText('Asked.')).toBeVisible();
  await page.getByRole('button', { name: 'OK' }).click();
  await pc.order('command', { kind: 'message', more: { title: 'Dinner', body: 'Come down please', fullScreen: true } });
  await expect(page.getByText('Come down please')).toBeVisible();
  await page.getByRole('button', { name: 'OK' }).click();
  await expect(page.getByText('Come down please')).toBeHidden();
});

test('signing in with every kind, and changing it', async ({ page, pc }) => {
  await pc.order('policy', { child: 1, settings: OPEN });
  await pc.order('policy', { settings: OPEN });
  await pc.order('edit', { kind: 'child', path: pc.kids[1], method: `/children/${pc.kids[1]}/credential`, body: { kind: 'pin', secret: '4711' } });
  await page.waitForTimeout(1500); // the new sign-in reaches the computer
  await page.goto(pc.url);
  await page.getByRole('button', { name: /Switch child/ }).click();
  await page.getByRole('button', { name: 'Sam', exact: true }).click();
  await page.getByLabel('PIN').fill('1234');
  await page.keyboard.press('Enter');
  await expect(page.getByText('That’s not right')).toBeVisible();
  for (const k of '4711') await page.getByRole('button', { name: k, exact: true }).click();
  await page.getByRole('button', { name: 'OK' }).click();
  await expect(page.getByRole('dialog')).toBeHidden();
  await expect(page.getByText('Hi Sam')).toBeVisible();
  // A pattern, drawn twice.
  await page.getByRole('button', { name: 'My sign-in' }).click();
  await page.getByLabel('PIN').fill('4711');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'A pattern' }).click();
  const draw = async (dots: string) => {
    const box = (await page.locator('.pattern').boundingBox())!;
    const at = (d: string) => [box.x + ((((Number(d) - 1) % 3) * 2 + 1) / 6) * box.width, box.y + ((Math.floor((Number(d) - 1) / 3) * 2 + 1) / 6) * box.height] as const;
    await page.mouse.move(...at(dots[0]));
    await page.mouse.down();
    for (const d of dots) await page.mouse.move(...at(d), { steps: 4 });
    await page.mouse.up();
  };
  await draw('14789');
  await expect(page.getByText('Once more, to be sure.')).toBeVisible();
  await draw('14789');
  await expect(page.locator('.pattern')).toBeHidden();
  // The next lock ends it, and the default child is back.
  await pc.order('seat', { locked: true });
  await expect(page.getByText('One moment…')).toBeVisible();
  await pc.order('seat', { locked: false });
  await expect(page.getByText('Hi Alex')).toBeVisible();
  await page.getByRole('button', { name: /Switch child/ }).click();
  await page.getByRole('button', { name: 'Sam', exact: true }).click();
  await shot(page, 'pattern');
  await draw('14789');
  await expect(page.getByText('Hi Sam')).toBeVisible();
});

test('the PIN of parents', async ({ page, pc }) => {
  await pc.order('policy', { settings: OPEN });
  await pc.order('window', { mode: 'no_access' });
  await page.goto(pc.url);
  await expect(page.getByRole('heading', { name: 'Apps aren’t allowed at this time.' })).toBeVisible();
  const { pin } = await pc.order('server', { method: 'GET', path: `/devices/${pc.device}/pin` });
  await page.getByRole('button', { name: 'Admin' }).click();
  await page.getByLabel('PIN').fill(pin);
  await page.keyboard.press('Enter');
  await expect(page.getByText('Status and sync')).toBeVisible();
  await shot(page, 'admin');
  await page.getByRole('button', { name: 'Open-source licences' }).click();
  await expect(page.locator('.licences')).toContainText('github.com/miekg/dns');
  await page.getByRole('button', { name: '1 h', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Turn the rules back on' })).toBeVisible();
  await page.getByRole('button', { name: 'Close' }).click();
  await expect(page.getByRole('heading', { name: 'Rules paused' })).toBeVisible();
});

test('playing for time and in free time', async ({ page, pc }) => {
  await pc.order('policy', { settings: OPEN });
  const all = await pc.order('server', { method: 'GET', path: '/games' });
  const sums = (all.items ?? all).find((g: { gameKey?: string; key?: string }) => (g.gameKey ?? g.key) === 'arithmetic');
  const earning = await pc.order('server', { method: 'POST', path: '/earnings', body: {
    name: 'Sums', secondsPerCorrect: 120, maxMinutesPerWindow: 30, skips: 1, skipWindowMinutes: 60, repeatPenaltyPct: 10, repeatForgetAfter: 15, minSeconds: 0, bankable: false, arcadeToLearning: false,
    items: [{ gameId: sums.id, weight: 1, gradeOffset: 0 }] } });
  const kid = await pc.order('server', { method: 'GET', path: `/children/${pc.kids[0]}` });
  for (const k of ['$schema', 'id', 'createdAt', 'updatedAt', 'createdBy', 'updatedBy', 'usedBy']) delete kid[k];
  await pc.order('edit', { kind: 'child', path: pc.kids[0], method: `/children/${pc.kids[0]}`, body: { ...kid, earningOverrideId: earning.id } });
  await pc.order('window', { mode: 'time_limited', minutes: 1, more: { earningAllowed: true } });
  await page.goto(pc.url);
  await page.getByRole('button', { name: 'Earn time' }).click();
  const frame = async () => (await (await page.locator('iframe').elementHandle())!.contentFrame())!;
  /** The game shows something and has said that it is ready, which it does right after. */
  const ready = async () => expect(async () => { expect(await (await frame()).evaluate(() => document.body.innerText.length)).toBeGreaterThan(3); await (await frame()).evaluate(() => new Promise((r) => { setTimeout(r, 100); })); }).toPass();
  /** Presses a button that brings a new round, and waits until the old one is gone. */
  const round = async (button: string) => {
    const src = await page.locator('iframe').getAttribute('src');
    await page.getByRole('button', { name: button }).click();
    await expect(page.locator('iframe')).not.toHaveAttribute('src', src!);
  };
  const submit = async (passed: boolean, result: object) => (await frame()).evaluate(([p, r]) => (window as any).MDMBridge.submitAnswer(p, r), [passed, result] as const);
  await ready();
  await expect(page.getByRole('button', { name: 'Skip (1 left)' })).toBeVisible();
  await page.waitForTimeout(400);
  await shot(page, 'play');
  await submit(false, { answer: '12' });
  await expect(page.getByText('Not quite. The answer is 12.')).toBeVisible();
  await round('Try again (half time)');
  await ready();
  await submit(true, { stars: 3 });
  await expect(page.getByText('+1 min')).toBeVisible();
  await shot(page, 'solved');
  await round('Next');
  await ready();
  // A crash makes skipping free; the one skip is still there afterwards.
  await (await frame()).evaluate(() => { setTimeout(() => { throw new Error('broken'); }, 0); });
  await expect(page.getByText('so skipping it is free')).toBeVisible();
  await page.getByRole('button', { name: 'Skip', exact: true }).click();
  await expect(page.getByRole('button', { name: 'Skip (1 left)' })).toBeVisible();
  // The one skip that counts brings a new puzzle as well, and then there is none left.
  const first = await page.locator('iframe').getAttribute('src');
  await page.getByRole('button', { name: 'Skip (1 left)' }).click();
  await expect(page.locator('iframe')).not.toHaveAttribute('src', first!);
  await ready();
  await expect(page.getByRole('button', { name: 'No skips left' })).toBeDisabled();
  // A game that hangs can't keep the child there.
  await (await frame()).evaluate(() => { setTimeout(() => { const end = Date.now() + 40_000; while (Date.now() < end); }, 0); });
  await expect(page.getByText('This game ran into a problem.')).toBeVisible({ timeout: 30_000 });
  await page.getByRole('button', { name: 'Back' }).click();
  await expect(page.getByRole('heading', { name: '2 min' })).toBeVisible();
  // Clicking through ends earning, and the page says why.
  await pc.order('window', { mode: 'time_limited', minutes: 5, more: { earningAllowed: true } });
  await expect(page.getByRole('heading', { name: '5 min' })).toBeVisible();
  await page.getByRole('button', { name: 'Earn time' }).click();
  for (let i = 0; i < 10; i++) {
    await ready();
    await submit(false, {});
    if (i === 9) break;
    const src = await page.locator('iframe').getAttribute('src');
    await page.getByRole('button', { name: 'Another one' }).click();
    await expect(page.locator('iframe')).not.toHaveAttribute('src', src!);
  }
  await expect(page.getByText('You answered too fast')).toBeVisible();
  await expect(page.getByRole('button', { name: /Try again/ })).toHaveCount(0);
  await shot(page, 'clicked-through');
  await page.getByRole('button', { name: 'Close' }).click();
  await page.getByRole('button', { name: 'Earn time' }).click();
  await expect(page.getByText('You answered too fast')).toBeVisible();
  await page.getByRole('button', { name: 'Close' }).click();
  // In free time "Another one" always brings a new puzzle.
  await pc.order('edit', { kind: 'child', path: pc.kids[0], method: `/children/${pc.kids[0]}`, body: { ...kid, earningOverrideId: earning.id, arcade: [{ gameId: sums.id }] } });
  await pc.order('window', { mode: 'unlimited' });
  const tile = page.getByRole('button', { name: 'Arithmetic', exact: true });
  await expect(tile.locator('img')).toHaveJSProperty('naturalWidth', 480);
  await shot(page, 'games');
  await tile.click();
  await shot(page, 'grades');
  await page.getByRole('dialog').getByRole('button', { name: /your grade/ }).click();
  for (let i = 0; i < 2; i++) {
    await ready();
    const src = await page.locator('iframe').getAttribute('src');
    await page.getByRole('button', { name: 'Another one' }).click();
    await expect(page.locator('iframe')).not.toHaveAttribute('src', src!);
  }
  await ready();
  await page.getByRole('button', { name: 'Back' }).click();
  // A game that earns while nothing else is allowed keeps the page on the whole screen.
  await pc.order('window', { mode: 'time_limited', minutes: 0, more: { earningAllowed: true } });
  await expect.poll(async () => (await pc.order('plan')).cover).not.toBe('');
  await page.getByRole('button', { name: 'Earn time' }).click();
  await ready();
  await expect.poll(() => pc.order('plan')).toEqual({ cover: '', playing: true });
  await page.getByRole('button', { name: 'Back' }).click();
  await expect.poll(async () => (await pc.order('plan')).playing).toBe(false);
});
