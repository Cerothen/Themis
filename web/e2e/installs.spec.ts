import type { Page } from '@playwright/test';
import { expect, test } from './app';

type Command = { id: string; kind: string; status: string; payload: Record<string, unknown>; result: unknown; createdAt: string; ackedAt: string };

/** A device played by the test: it answers each command at once. */
async function play(page: Page, answer: (c: Command) => unknown, os?: string) {
  const commands: Command[] = [];
  if (os) {
    const change = (d: Record<string, unknown>) => ({ ...d, os });
    await page.route(/\/api\/v1\/devices(\/[^/?]+)?(\?.*)?$/, async (route) => {
      if (route.request().method() !== 'GET') return route.continue();
      const r = await route.fetch(), body = (await r.json()) as Record<string, unknown> | Record<string, unknown>[];
      await route.fulfill({ response: r, json: Array.isArray(body) ? body.map(change) : change(body) });
    });
  }
  await page.route('**/api/v1/devices/*/commands', (route) => {
    if (route.request().method() !== 'POST') return route.fulfill({ json: [...commands].reverse() });
    const now = new Date(Date.now() + commands.length).toISOString();
    const c: Command = { id: `c${commands.length}`, payload: {}, ...(route.request().postDataJSON() as { kind: string }), status: 'done', result: {}, createdAt: now, ackedAt: now };
    c.result = answer(c) ?? {};
    commands.push(c);
    return route.fulfill({ status: 201, json: { ...c, status: 'delivered' } });
  });
  await page.route('**/api/v1/devices/*/commands/c*', (route) => route.fulfill({ json: commands.find((c) => route.request().url().endsWith(`/${c.id}`)) }));
  return commands;
}
const open = async (page: Page, os = 'android') => {
  await page.goto(`/devices/${os}`);
  await page.locator('tbody tr').first().getByRole('button', { name: /Open|Edit/ }).first().click();
};

test('an app from the store and a file go to a tablet, and the list says what is held back', async ({ app, page }) => {
  const commands = await play(page, (c) => ({ message: c.payload.source === 'file' ? 'Installed Paint' : 'Installed org.example.paint' }));
  await page.route('**/api/v1/devices/*/apps', (route) => route.fulfill({ json: [
    { package: 'org.example.one', label: 'One', launchable: true, system: false, state: 'suspended' },
    { package: 'org.example.two', label: 'Two', launchable: true, system: false, state: 'blocked' },
    { package: 'org.example.three', label: 'Three', launchable: true, system: false },
    { package: 'org.example.agent', label: 'Keeper', launchable: true, system: false, own: true },
    { package: 'org.example.push', label: 'Pusher', launchable: true, system: false, wakes: true },
  ] }));
  await page.route('**/api/v1/apps/*/icon', (route) => route.fulfill({ contentType: 'image/svg+xml', body: '<svg xmlns="http://www.w3.org/2000/svg"/>' }));
  const files = [{ id: 'f1', name: 'Paint', os: 'android', source: 'file', active: true, fileName: 'paint.apk', packageName: 'org.example.paint', version: '1.2', sha256: '', size: 2_500_000, createdAt: new Date().toISOString() }];
  await page.route('**/api/v1/devices/*/required-software', (route) => route.fulfill({ json: [
    { package: 'org.example.three', name: 'Three', groups: ['School'], source: 'play', state: 'installed', installedVersion: '1' },
    { package: 'org.example.four', name: 'Four', groups: ['School', 'Fun'], source: 'file', fileId: 'f4', version: '2.0', state: 'failed', message: 'Not enough space', nextTry: new Date(Date.now() + 3_600_000).toISOString() },
  ] }));
  let uploads = 0;
  await page.route('**/api/v1/app-files', (route) => {
    if (route.request().method() === 'POST') { uploads++; return route.fulfill({ status: 201, json: files[0] }); }
    return route.fulfill({ json: uploads ? files : [] });
  });
  await open(page);
  await app.tab('Apps');
  await expect(page.getByRole('row', { name: /One/ }).getByText('Suspended by you')).toBeVisible();
  await expect(page.getByRole('row', { name: /Two/ }).getByText('Blocked by the rules now')).toBeVisible();
  // Looking for a name finds the id too.
  await page.getByRole('columnheader', { name: /^Name/ }).getByRole('button').last().click();
  await page.getByPlaceholder('Name', { exact: true }).fill('example.two');
  await expect(page.getByRole('row', { name: /One/ })).toHaveCount(0);
  await expect(page.getByRole('row', { name: /Two/ })).toBeVisible();
  await page.getByPlaceholder('Name', { exact: true }).fill('');
  await page.keyboard.press('Escape');
  // The app that manages the tablet can't be taken away by mistake.
  await expect(page.getByRole('row', { name: /Keeper/ }).getByText('Manages this device')).toBeVisible();
  await expect(page.getByRole('row', { name: /Keeper/ }).getByRole('button')).toHaveCount(0);
  // The push app that wakes it can't be suspended, and is removed only after a warning.
  await expect(page.getByRole('row', { name: /Pusher/ }).getByText('Wakes this device')).toBeVisible();
  await page.getByRole('row', { name: /Pusher/ }).getByRole('button').click();
  await expect(page.getByRole('menuitem', { name: 'Suspend' })).toHaveCount(0);
  await page.getByRole('menuitem', { name: 'Uninstall' }).click();
  await expect(page.getByText('The server wakes this device through Pusher.', { exact: false })).toBeVisible();
  await page.getByRole('dialog').filter({ hasText: 'through Pusher' }).getByRole('button', { name: 'Cancel' }).first().click();

  // An app that a group asks for and that is not there stands out, with the reason.
  const four = page.getByRole('row', { name: /Four/ });
  await expect(page.getByRole('dialog').getByRole('row').nth(1)).toContainText('Four');
  await expect(four).toContainText('Not installed');
  await expect(four).toContainText('The last try failed. Not enough space. Next try in ');
  await expect(four).toContainText('School, Fun');
  // An app is saved to the library with one click, but not one that isn't there.
  await expect(page.getByRole('menuitem')).toHaveCount(0); // the menu before fades out
  await page.getByRole('row', { name: /One/ }).getByRole('button').click();
  await page.getByRole('menuitem', { name: 'Back up to the server' }).click();
  await expect(page.getByText('Back up org.example.one: Done')).toBeVisible();
  await four.getByRole('button').click();
  await expect(page.getByRole('menuitem', { name: 'Back up to the server' })).toHaveCount(0);
  await page.getByRole('menuitem', { name: 'Install now' }).click();
  await page.getByRole('row', { name: /Three/ }).getByRole('button').click();
  await page.getByRole('menuitem', { name: 'Uninstall' }).click();
  await expect(page.getByText('Three It will be installed again, because the device should always have it: School.')).toBeVisible();
  await page.getByRole('dialog').filter({ hasText: 'installed again' }).getByRole('button', { name: 'Cancel' }).first().click();

  // Uploading from here chooses the new software, so that only Install is left.
  await app.dialog().getByRole('button', { name: 'New', exact: true }).click();
  await page.locator('input[type=file]').setInputFiles({ name: 'paint.apk', mimeType: 'application/octet-stream', buffer: Buffer.from('PK') });
  await app.dialog().getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page.getByRole('combobox', { name: 'Software' })).toHaveValue('Paint 1.2');
  await page.getByRole('button', { name: 'Install', exact: true }).click();
  await expect(page.getByText('Installed Paint')).toBeVisible();

  await page.getByText('Google Play', { exact: true }).click();
  const link = page.getByLabel('Link or ID');
  await link.fill('paint');
  await link.blur();
  await expect(page.getByText('A Google Play link or a package ID')).toBeVisible();
  await link.fill('https://play.google.com/store/apps/details?id=org.example.paint&hl=en');
  await app.button('Install').first().click();
  await expect(page.getByText('Installed org.example.paint')).toBeVisible();
  expect(commands.map((c) => c.payload)).toEqual([{ package: 'org.example.one' }, { source: 'file', id: 'f4', name: 'Four' }, { source: 'file', id: 'f1' }, { source: 'play', id: 'org.example.paint' }]);
});

test('package managers of a Windows computer', async ({ app, page }) => {
  const packages = [
    { manager: 'winget', id: 'Git.Git', name: 'Git', version: '2.40', available: '2.47', apps: ['git-bash.exe', 'c:/git/*'] },
    { manager: 'manual', id: 'ARP\\Paint_is1', name: 'Paint 1.0', version: '1.0', apps: ['paint.exe'] },
    { manager: 'manual', id: 'ARP\\{1-2}', name: 'Some Runtime', version: '14' },
    { manager: 'unigetui', id: 'npm/typescript', name: 'TypeScript', version: '5.9' },
  ];
  await page.route('**/api/v1/devices/*/apps', (route) => route.fulfill({ json: [
    { package: 'git-bash.exe', label: 'Git Bash', launchable: true, system: false },
    { package: 'c:/git/*', label: 'Git', launchable: false, system: false },
    { package: 'paint.exe', label: 'Paint', launchable: true, system: false },
    { package: 'example.blocks_8wekyb3d8bbwe', label: 'Blocks', launchable: true, system: false },
    { package: 'notepad.exe', label: 'Notepad', launchable: true, system: true },
  ] }));
  const commands = await play(page, (c) => {
    if (c.kind === 'package_list') return { managers: [{ id: 'winget', installed: true }, { id: 'chocolatey', installed: false }, { id: 'unigetui', installed: false }], packages };
    if (c.kind === 'package_search') return { packages: [{ manager: 'winget', id: 'Mozilla.Firefox', name: 'Mozilla Firefox', version: '146.0' }] };
    return { message: 'Fine' };
  }, 'windows');
  await open(page, 'windows');
  await app.tab('Apps');
  // The computer is asked by itself, and each program is there once, with its source.
  const from = (row: RegExp, source: string) => expect(page.getByRole('row', { name: row })).toContainText(source);
  await from(/Git Bash/, 'winget');
  await expect(page.getByRole('row', { name: /Git/ })).toHaveCount(1);
  await from(/paint\.exe/, 'Manual');
  await from(/Some Runtime/, 'Manual');
  await from(/TypeScript/, 'npm (UniGetUI)');
  await from(/Blocks/, 'Microsoft Store');
  await from(/Notepad/, 'Windows');
  if (process.env.SHOT) await page.screenshot({ path: process.env.SHOT });
  await page.getByRole('row', { name: /Some Runtime/ }).getByRole('button').last().click();
  await expect(page.getByRole('menuitem', { name: 'Suspend' })).toHaveCount(0);
  await page.getByRole('menuitem', { name: 'Uninstall' }).click();
  await page.getByRole('button', { name: 'Uninstall', exact: true }).click();
  await expect(page.getByText('Remove Some Runtime: Done')).toBeVisible();
  // Something changed, so it is asked again.
  await expect.poll(() => commands.filter((c) => c.kind === 'package_list').length).toBe(2);
  await page.getByText('Package managers', { exact: true }).click();
  await app.button('Install Chocolatey').click();
  await page.getByRole('row', { name: /Git\.Git/ }).getByRole('button', { name: 'Update' }).click();
  await page.getByLabel('Name of the software').fill('firefox');
  await page.keyboard.press('Enter');
  await page.getByRole('row', { name: /Mozilla\.Firefox/ }).getByRole('button', { name: 'Install' }).click();
  await expect(page.getByText('Install Mozilla Firefox: Done')).toBeVisible();
  expect(commands.filter((c) => c.kind !== 'package_list').map((c) => [c.kind, c.payload.manager ?? c.payload.source, c.payload.id ?? c.payload.query ?? c.payload.package])).toEqual([
    ['uninstall_app', undefined, 'ARP\\{1-2}'], ['install_manager', 'chocolatey', undefined], ['package_update', 'winget', 'Git.Git'],
    ['package_search', 'winget', 'firefox'], ['install_app', 'winget', 'Mozilla.Firefox'],
  ]);
  // Leaves the computer to the tests that change it.
  await app.dialog().getByRole('button', { name: 'Close' }).first().click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
});

test('a terminal shows what the shell prints and sends what is typed', async ({ app, page }) => {
  const prompt = '\x1b[32m     \x1b7\x1b[5D🤖\x1b8\x1b7\x1b[2D❯\x1b8themis@Kitchen-tablet\x1b[0m:/storage/emulated/0 # ';
  let shown = Buffer.from(prompt).toString('latin1'), typed = '', closed = 0, sized = false;
  let ended = false;
  await page.route('**/api/v1/devices/*/terminal', (route) => { sized = !!(route.request().postDataJSON() as { cols: number }).cols; return route.fulfill({ status: 201, json: { id: 't1' } }); });
  await page.route('**/api/v1/terminals/t1/output*', async (route) => {
    const after = Math.max(0, Number(new URL(route.request().url()).searchParams.get('after')));
    if (after >= shown.length && !ended) await new Promise((r) => setTimeout(r, 200));
    await route.fulfill({ json: { data: Buffer.from(shown.slice(after), 'latin1').toString('base64'), next: shown.length, started: true, line: false, ended } });
  });
  await page.route('**/api/v1/terminals/t1/input', (route) => {
    const text = Buffer.from((route.request().postDataJSON() as { data?: string }).data ?? '', 'base64').toString();
    typed += text;
    shown += text.replaceAll('\r', `\r\nfile.txt\r\n${Buffer.from(prompt).toString('latin1')}`);
    return route.fulfill({ status: 204 });
  });
  await page.route('**/api/v1/terminals/t1', (route) => { closed++; return route.fulfill({ status: 204 }); });
  await open(page);
  await app.tab('Terminal');
  await app.button('Connect').click();
  const term = page.getByRole('group', { name: 'Terminal' });
  await expect(term.locator('.xterm-rows')).toContainText('❯ themis@Kitchen-tablet:/storage/emulated/0 #');
  await page.keyboard.type('dir');
  await page.keyboard.press('Enter');
  await expect(term.locator('.xterm-rows')).toContainText('file.txt');
  expect(typed).toBe('dir\r');
  expect(sized).toBe(true);
  ended = true;
  await expect(page.getByText('The shell has ended.')).toBeVisible();
  ended = false;
  await app.button('Connect again').click();
  await expect(term.locator('.xterm-rows')).toContainText('❯ themis@Kitchen-tablet:/storage/emulated/0 #');
  await app.button('Disconnect').click();
  await expect.poll(() => closed).toBe(1);
});

test('a plain shell on Android can be elevated, and says why when it can\'t', async ({ app, page }) => {
  const b64 = (s: string) => Buffer.from(s).toString('base64');
  const asked: boolean[] = [], typed: string[] = [], closed: string[] = [];
  let why = 'adb_no_wifi';
  await page.route('**/api/v1/devices/*/terminal', (route) => {
    const { elevate } = route.request().postDataJSON() as { elevate: boolean };
    asked.push(elevate);
    return route.fulfill({ status: 201, json: { id: elevate ? `adb${asked.length}` : 'plain' } });
  });
  await page.route('**/api/v1/terminals/*/output*', async (route) => {
    const url = new URL(route.request().url());
    const adb = url.pathname.includes('/adb');
    const text = adb ? 'as adb #' : 'as the app #';
    if (adb && why) return route.fulfill({ json: { data: '', next: 0, started: true, line: false, ended: true, why } });
    const again = Number(url.searchParams.get('after')) > 0;
    if (again) await new Promise((r) => setTimeout(r, 200));
    return route.fulfill({ json: { data: again ? '' : b64(text), next: text.length, started: true, line: !adb, rights: adb ? 'adb' : 'app', ended: false } });
  });
  await page.route('**/api/v1/terminals/*/input', (route) => {
    typed.push(Buffer.from((route.request().postDataJSON() as { data?: string }).data ?? '', 'base64').toString());
    return route.fulfill({ status: 204 });
  });
  await page.route(/\/api\/v1\/terminals\/\w+$/, (route) => { closed.push(route.request().url().split('/').pop()!); return route.fulfill({ status: 204 }); });
  await open(page);
  await app.tab('Terminal');
  await app.button('Connect').click();
  const rows = page.getByRole('group', { name: 'Terminal' }).locator('.xterm-rows');
  await expect(rows).toContainText('as the app #');
  // A shell without a terminal: the device turns this line into a signal.
  await page.keyboard.press('Control+c');
  await expect.poll(() => typed.join('')).toBe('\x03\n');
  await app.button('Elevate').click();
  await expect(page.getByText('Not elevated: The device isn\'t on Wi-Fi.')).toBeVisible();
  await expect(rows).toContainText('as the app #');
  expect(closed).toEqual(['adb2']);
  why = '';
  await app.button('Elevate').click();
  await expect(rows).toContainText('as adb #');
  await expect(page.getByRole('button', { name: 'Elevate' })).toHaveCount(0);
  expect(closed).toEqual(['adb2', 'plain']);
  typed.length = 0;
  await page.keyboard.press('Control+c');
  await page.keyboard.press('Control+x');
  await expect.poll(() => typed.join('')).toBe('\x03\x18');
  // With text selected they copy, and the shell hears nothing.
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await rows.getByText('as adb #').dblclick({ position: { x: 25, y: 5 }, force: true });
  typed.length = 0;
  await page.keyboard.press('Control+c');
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toMatch(/^(as|adb)$/);
  expect(typed.join('')).toBe('');
  await page.keyboard.press('Control+v');
  await expect.poll(() => typed.join('')).toMatch(/(as|adb)/);
  await app.button('Disconnect').click();
});
