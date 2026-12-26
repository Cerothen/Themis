import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import type { Locator } from '@playwright/test';
import { expect, test } from './app';

/** Packs a game folder the way an author would. */
function pack(folder: string) {
  const tar = join(mkdtempSync(join(tmpdir(), 'game-')), 'game.tar');
  execFileSync('tar', ['-cf', tar, '-C', folder, '.']);
  return tar;
}

test.describe('sandbox', () => {
  // The probe tries what must be refused, and the browser says so in the console.
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the fixture names from the pattern
  test.use({ allow: async ({}, use) => { await use([/example\.org/, /Content Security Policy/i, /ERR_FAILED|ERR_BLOCKED/, /Permission/i, /^401 GET \/api\/v1\/me$/]); } });

  test('a game does everything a page can and nothing more', async ({ app, page }) => {
    await page.goto('/learning/customGames');
    await page.locator('input[type=file]').setInputFiles(pack('../shared/games/probe'));
    // It asks for the camera, so the parent is asked at once.
    await expect(app.dialog().getByText('What Sandbox probe may do')).toBeVisible();
    await expect(app.dialog().getByText('Never allowed in the tests')).toBeVisible();
    await expect(page.getByLabel('Use the camera')).not.toBeChecked();
    await expect(page.getByLabel('Keep the screen on')).toBeChecked();
    await app.dialog().getByRole('button', { name: 'Cancel' }).click();
    const row = page.getByRole('row', { name: /Sandbox probe/ });
    await expect(row.getByText('Waiting for you')).toBeVisible();
    await row.getByRole('button', { name: 'Try' }).click();
    await expect(page.getByText(/^(Solved|Passed|Failed:.*)/).first()).toBeVisible({ timeout: 25_000 });
    await expect(page.getByText(/^Failed:/)).toHaveCount(0);
  });
});

/** The complete example of the specification, which people and AI assistants start from. */
function specExample() {
  const spec = readFileSync('../docs/spec/game-packages.md', 'utf8').split('## 9. Complete example')[1]!;
  const dir = join(mkdtempSync(join(tmpdir(), 'spec-')), 'missing-part');
  mkdirSync(dir);
  writeFileSync(join(dir, 'manifest.json'), /```json\n([\s\S]*?)\n```/.exec(spec)![1]!);
  writeFileSync(join(dir, 'index.html'), /```html\n([\s\S]*?)\n```/.exec(spec)![1]!);
  return dir;
}

/** A parent's own picture on a game's General tab, and the game's own again. */
async function replacePicture(dialog: Locator, packed: string) {
  const picture = dialog.locator('img');
  await expect(picture).toHaveAttribute('src', packed);
  await dialog.locator('input[type=file]').setInputFiles('../docs/guide/images/game-shapes.webp');
  await expect(dialog.getByRole('button', { name: 'Use the game’s own' })).toBeVisible();
  await expect(picture).not.toHaveAttribute('src', packed);
  await expect(picture).toHaveJSProperty('naturalWidth', 480);
  await dialog.getByRole('button', { name: 'Use the game’s own' }).click();
  await expect(dialog.getByRole('button', { name: 'Use the game’s own' })).toHaveCount(0);
  await expect(picture).toHaveAttribute('src', packed);
}

test('a built-in game shows its picture, which a parent can replace', async ({ app, page }) => {
  await page.goto('/learning/games');
  await page.getByRole('row', { name: /Tangram/ }).getByText('Tangram').click();
  await app.dialog().getByRole('tab', { name: 'General' }).click();
  const picture = app.dialog().locator('img');
  await expect(picture).toHaveJSProperty('naturalWidth', 480);
  await replacePicture(app.dialog(), (await picture.getAttribute('src'))!);
  await app.dialog().getByRole('button', { name: 'Cancel' }).click(); // lets go of the game for the tests after this one
});

test('the example of the specification installs from a compressed file and plays', async ({ app, page }) => {
  await page.goto('/learning/customGames');
  const saving = page.waitForEvent('download');
  await page.getByRole('button', { name: 'Game Specification' }).click();
  const saved = await saving;
  expect(saved.suggestedFilename()).toBe('game-packages-3.0.md');
  expect(readFileSync(await saved.path(), 'utf8')).toBe(readFileSync('../docs/spec/game-packages.md', 'utf8'));

  const dir = specExample();
  await page.screenshot({ path: join(dir, 'preview.png') });
  execFileSync('tar', ['-czf', `${dir}.tar.gz`, '-C', join(dir, '..'), 'missing-part']);
  await page.locator('input[type=file]').setInputFiles(`${dir}.tar.gz`);
  await expect(app.dialog().getByText('What Missing Part may do')).toBeVisible();
  await expect(app.dialog().getByText('Notes about this package')).toHaveCount(0);
  await app.dialog().getByRole('button', { name: 'Save' }).click();
  const row = page.getByRole('row', { name: /Missing Part/ });
  // The picture of the package, then a parent's own, then the package's again.
  const picture = row.locator('img');
  await expect(picture).toHaveJSProperty('naturalWidth', 480);
  const packed = await picture.getAttribute('src');
  await row.getByText('Missing Part').click(); // a click on the row opens the game
  await app.dialog().getByRole('tab', { name: 'General' }).click();
  await replacePicture(app.dialog(), packed!);
  await page.keyboard.press('Escape');
  await row.getByRole('button', { name: 'Try' }).click();
  await expect(app.dialog().getByText('Ready')).toBeVisible();
  const game = app.dialog().frameLocator('iframe');
  const [, first, sum] = /(\d+) \+ \? = (\d+)/.exec((await game.locator('#task').textContent())!)!;
  await expect(game.locator('#answers button')).toHaveCount(4);
  await game.locator('#answers').getByRole('button', { name: String(Number(sum) - Number(first)), exact: true }).click();
  await expect(app.dialog().getByText('Passed')).toBeVisible();
  // Reset starts the same puzzle over.
  await app.dialog().getByRole('button', { name: 'Reset' }).click();
  await expect(app.dialog().getByText('Ready')).toBeVisible();
  await expect(app.dialog().getByText('Passed')).toHaveCount(0);
  await expect(game.locator('#task')).toContainText(`${first} + ? = ${sum}`);
});

test('every game can be tried', async ({ app, page }) => {
  await page.goto('/learning/games');
  await page.getByRole('row', { name: /Missing number/ }).getByRole('button', { name: 'Try' }).click();
  await expect(app.dialog().getByText('Ready')).toBeVisible();
  const task = app.dialog().frameLocator('iframe').locator('.stage');
  await expect(task).not.toBeEmpty();
  const before = await task.textContent();
  await app.dialog().getByLabel('Seed').fill('12345');
  await expect(task).not.toHaveText(before!);
});

test('a played round is replayed as the child had it', async ({ app, page }) => {
  await page.goto('/reports/learning');
  const row = page.getByRole('row', { name: /Arithmetic.*Wrong/ }).filter({ has: page.getByRole('button', { name: 'Replay' }) }).first();
  await row.getByRole('button', { name: 'Replay' }).click();
  const facts = app.dialog().getByRole('table').first();
  const fact = (name: string) => facts.getByRole('row', { name }).getByRole('cell').textContent();
  const game = app.dialog().frameLocator('iframe');
  // The game makes the same task from the seed, and shows the child's answer next to its own.
  await expect(game.locator('body')).toContainText((await fact('Task'))!.replace('?', '').trim());
  await expect(game.locator('body')).toContainText((await fact('Child’s answer'))!);
  await game.getByRole('button', { name: 'Right answer' }).click();
  await expect(game.locator('body')).toContainText((await fact('Right answer'))!);
});

test('a game that is random in play says what a replay can show', async ({ app, page }) => {
  let replay = 'START';
  await page.route('**/api/v1/custom-games', async (route) => {
    const r = await route.fetch();
    const games = (await r.json()) as { versions: { manifest: { replay: string } }[] }[];
    for (const g of games) for (const v of g.versions) v.manifest.replay = replay;
    await route.fulfill({ response: r, json: games });
  });
  const open = async () => {
    await page.goto('/reports/learning');
    await page.getByRole('row', { name: /Arithmetic.*Wrong/ }).filter({ has: page.getByRole('button', { name: 'Replay' }) }).first().getByRole('button', { name: 'Replay' }).click();
  };
  await open();
  await expect(app.dialog().getByText('What happened during play isn’t repeated')).toBeVisible();
  await expect(app.dialog().locator('iframe')).toBeVisible();
  replay = 'NONE';
  await open();
  await expect(app.dialog().getByText('This game can’t be replayed')).toBeVisible();
  await expect(app.dialog().getByRole('row', { name: 'Child’s answer' })).toBeVisible();
  await expect(app.dialog().locator('iframe')).toHaveCount(0);
});

test('deleting an old version warns about replays, which then open another version', async ({ app, page }) => {
  // The sample rounds were played with the shipped version; here they come from an earlier server.
  let deleted = false, asked = '';
  await page.route('**/api/v1/custom-games', async (route) => {
    const r = await route.fetch();
    type V = { version: string; shipped: boolean; active: boolean; sessions: number };
    const games = (await r.json()) as { key: string; versions: V[] }[];
    const g = games.find((x) => x.key === 'arithmetic')!;
    const now = g.versions[0]!;
    g.versions = [{ ...now, version: 'newer', sessions: 0 }, ...(deleted ? [] : [{ ...now, shipped: false, active: false }])];
    await route.fulfill({ response: r, json: games });
  });
  await page.route('**/versions/newer/replay-url', (route) => route.fulfill({ json: { url: '/healthz', expiresAt: new Date(Date.now() + 6e5).toISOString() } }));
  await page.route('**/api/v1/custom-games/*/versions/*?played=true', (route) => { deleted = true; asked = route.request().method(); return route.fulfill({ status: 204 }); });
  const replay = async () => {
    await page.goto('/reports/learning');
    await page.getByRole('row', { name: /Arithmetic.*Wrong/ }).filter({ has: page.getByRole('button', { name: 'Replay' }) }).first().getByRole('button', { name: 'Replay' }).click();
    await expect(app.dialog().locator('iframe')).toBeVisible();
  };
  await replay();
  await expect(app.dialog().getByText('was deleted')).toHaveCount(0);

  await page.goto('/learning/games');
  await page.getByRole('row', { name: /Arithmetic/ }).getByRole('button', { name: 'Edit' }).click();
  await page.getByRole('tab', { name: 'Versions' }).click();
  await expect(page.getByText('Earlier built-in')).toBeVisible();
  await page.getByRole('button', { name: 'Delete', exact: true }).click();
  await expect(page.getByText(/rounds in the learning report were played with this version/)).toBeVisible();
  await page.getByRole('dialog', { name: 'Delete this version?' }).getByRole('button', { name: 'Delete' }).click();
  await expect(page.getByText('Earlier built-in')).toHaveCount(0);
  expect(asked).toBe('DELETE');

  await replay();
  await expect(app.dialog().getByText('This is version newer')).toBeVisible();
});

test('free skips are a choice per game', async ({ app, page }) => {
  await page.goto('/learning/games');
  await page.getByRole('row', { name: /^.*Spelling/ }).getByRole('button', { name: 'Edit' }).click();
  await expect(app.dialog().getByLabel('Free skips')).toBeChecked();
  await app.dialog().getByRole('button', { name: 'Cancel' }).click();
  await page.getByRole('row', { name: /Tangram/ }).getByRole('button', { name: 'Edit' }).click();
  await app.dialog().getByLabel('Free skips').check();
  await app.save();
  const games = (await app.api('GET', '/games')) as { key: string; freeSkips: boolean }[];
  expect(games.filter((g) => g.freeSkips).map((g) => g.key).sort()).toEqual(['spelling', 'tangram', 'word_forge']);
});

test('a built-in game is downloaded, changed, uploaded and put back', async ({ app, page }) => {
  await page.goto('/learning/games');
  const row = page.getByRole('row', { name: /Word Search/i });
  await row.getByRole('button').last().click();
  const saving = page.waitForEvent('download');
  await page.getByRole('menuitem', { name: 'Download' }).click();
  const zip = await (await saving).path();
  const dir = mkdtempSync(join(tmpdir(), 'own-'));
  execFileSync('unzip', ['-q', zip, '-d', dir]);
  const manifest = JSON.parse(readFileSync(join(dir, 'manifest.json'), 'utf8'));
  writeFileSync(join(dir, 'manifest.json'), JSON.stringify({ ...manifest, version: '2.0-mine' }));
  execFileSync('tar', ['-czf', `${dir}.tar.gz`, '-C', dir, '.']);
  await page.goto('/learning/customGames');
  await page.locator('input[type=file]').setInputFiles(`${dir}.tar.gz`);
  await app.dialog().getByRole('button', { name: 'Save' }).click();
  const mine = page.getByRole('row', { name: /2\.0-mine/ });
  await expect(mine.getByText('Active')).toBeVisible();
  const first = page.getByRole('row', { name: new RegExp(manifest.version) });
  await first.getByRole('button', { name: 'Make active' }).click();
  await expect(first.getByText('Active')).toBeVisible();
  await expect(mine.getByRole('button', { name: 'Make active' })).toBeVisible();

  await page.goto('/learning/games');
  await row.getByRole('button', { name: 'Edit' }).click();
  await app.tab('Versions');
  await expect(app.dialog().getByText('2.0-mine')).toBeVisible();
  await app.dialog().getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('dialog', { name: 'Delete this version?' }).getByRole('button', { name: 'Delete' }).click();
  await expect(page.getByText('2.0-mine')).toHaveCount(0);
});

test('a game reads aloud and lights up each word', async ({ app, page }) => {
  // The browser of the tests has no voices, so one that says two words and stays at the second.
  await page.addInitScript(() => {
    const voice = { name: 'Test', lang: 'en-CA', default: true, localService: true, voiceURI: 'test' };
    const said: string[] = [];
    Object.assign(window, { said });
    Object.defineProperty(window, 'SpeechSynthesisUtterance', { value: class { constructor(public text: string) {} } });
    Object.defineProperty(window, 'speechSynthesis', { value: {
      speaking: false, pending: false, getVoices: () => [voice], addEventListener() {}, removeEventListener() {}, resume() {}, cancel() {},
      speak(u: { text: string; onboundary: (e: object) => void }) { said.push(u.text); setTimeout(() => u.onboundary({ name: 'word', charIndex: u.text.indexOf(' ') + 1, charLength: 1 }), 50); },
    } });
  });
  await page.goto('/learning/games');
  await page.getByRole('row', { name: /Word problems/ }).getByRole('button', { name: 'Try' }).click();
  await expect(app.dialog().getByText('Ready')).toBeVisible();
  const game = app.dialog().frameLocator('iframe');
  await game.getByRole('button', { name: 'Read it aloud' }).click();
  const words = (await game.locator('h1').textContent())!.split(' ');
  await expect(game.locator('.lit')).toHaveText(words[1]!);
  expect(await page.evaluate(() => (window as unknown as { said: string[] }).said)).toEqual([expect.stringContaining(`${words[0]} ${words[1]}`)]);
});

test('a grade is chosen while trying a game', async ({ app, page }) => {
  await page.goto('/learning/games');
  await page.getByRole('row', { name: /Missing number/ }).getByRole('button', { name: 'Try' }).click();
  const grade = app.dialog().getByRole('combobox', { name: 'Grade' });
  await app.pick('Grade', '3');
  await expect(grade).toHaveValue('G3');
  await expect(app.dialog().getByText('Ready')).toBeVisible();
});

test('lists open in front of an editor inside an editor', async ({ app, page }) => {
  await page.goto('/learning/games');
  await page.getByRole('row', { name: /Missing number/ }).getByRole('button', { name: 'Edit' }).click();
  await app.dialog().getByRole('button', { name: 'Try' }).click();
  await app.pick('Grade', '2');
  await expect(app.dialog().getByRole('combobox', { name: 'Grade' })).toHaveValue('G2');
});

test('a game group takes all games, none, and new ones by itself', async ({ app }) => {
  const all = ((await app.api('GET', '/games')) as object[]).length;
  await app.create('/learning/gameGroups', 'game group', 'Everything', async () => {
    await app.tab('Games');
    const rows = app.dialog().getByRole('button', { name: 'Remove', exact: true });
    await app.button('Add all').click();
    await expect(rows).toHaveCount(all);
    await expect(app.button('Add all')).toBeDisabled();
    await app.button('Remove all').click();
    await expect(rows).toHaveCount(0);
    await app.button('Add all').click();
    await app.dialog().getByLabel('Add new education games automatically').check();
  });
  const groups = (await app.api('GET', '/game-groups')) as { name: string; autoAddArcade: boolean; autoAddEducation: boolean; games: object[] }[];
  const made = groups.find((g) => g.name === 'Everything')!;
  expect([made.autoAddEducation, made.autoAddArcade, made.games.length]).toEqual([true, false, all]);
});

test('a game group takes only the education games', async ({ app, page }) => {
  // One of the server's own games counts as an arcade game here; they are all for learning.
  const games = ((await app.api('GET', '/games')) as { name: string; arcade: boolean }[]).map((g) => (g.name === 'Tangram' ? { ...g, arcade: true } : g));
  await page.route('**/api/v1/games', (route) => route.fulfill({ json: games }));
  await page.goto('/learning/gameGroups');
  await app.button('New game group').click();
  await app.tab('Games');
  await app.button('Add education').click();
  const rows = app.dialog().getByRole('button', { name: 'Remove', exact: true });
  await expect(rows).toHaveCount(games.filter((g) => !g.arcade).length);
  await expect(app.dialog().getByText('Tangram')).toHaveCount(0);
  await expect(app.button('Add education')).toBeDisabled();
  await app.button('Add all').click();
  await expect(rows).toHaveCount(games.length);
  await expect(app.dialog().getByText('Arcade', { exact: true }).first()).toBeVisible();
});

test('an earning mix: groups decide from top to bottom, a game’s own values first, and the preview shows it', async ({ app, page }) => {
  const games = (await app.api('GET', '/games')) as { id: string; name: string }[];
  const id = (name: string) => games.find((g) => g.name === name)!.id;
  await app.api('POST', '/game-groups', { name: 'Mix numbers', autoAddArcade: false, autoAddEducation: false, games: [{ gameId: id('Tangram') }, { gameId: id('Scale Balancer') }] });
  await app.api('POST', '/game-groups', { name: 'Mix double', autoAddArcade: false, autoAddEducation: false, games: [{ gameId: id('Tangram') }] });
  const dialog = app.dialog;
  const link = async (name: string) => {
    await dialog().getByRole('button', { name: 'Link', exact: true }).click();
    await page.getByPlaceholder('Find').fill(name);
    await page.getByRole('menuitem', { name }).click();
  };
  const part = (name: string) => dialog().getByRole('group', { name });
  const set = async (inside: ReturnType<typeof part>, row: number, label: string, option: string) => {
    await inside.getByRole('combobox', { name: label }).nth(row).click();
    await page.getByRole('option', { name: option, exact: true }).click();
  };
  const row = (name: string) => dialog().locator('tbody tr', { hasText: name });
  await app.create('/learning/earning', 'earning', 'Mixed up', async () => {
    await app.tab('Preview');
    await expect(dialog().getByText(/No games are linked/)).toBeVisible();
    await expect(row('Arithmetic')).toBeVisible();
    await app.tab('Question mix');
    await link('Scale Balancer');
    await link('Mix numbers');
    await link('Mix double');
    const groups = part('Game groups');
    const single = part('Single games');
    await set(groups, 0, 'Weight', 'Weight 3');
    await set(groups, 0, 'Time', 'Time ×0.5');
    await set(groups, 1, 'Time', 'Time ×2');
    await set(single, 0, 'Time', 'Time ×3');
    await app.tab('Preview');
    await expect(row('Tangram')).toContainText('×0.5Mix numbers');
    await expect(row('Tangram')).toContainText('0:30');
    await expect(row('Scale Balancer')).toContainText('3Mix numbers');
    await expect(row('Scale Balancer')).toContainText('×3this game');
    await expect(row('Scale Balancer')).toContainText('50 %');
    // The other group goes first now and sets only the time.
    await app.tab('Question mix');
    await groups.getByRole('button', { name: 'Move down' }).first().click();
    await app.tab('Preview');
    await expect(row('Tangram')).toContainText('×2Mix double');
    await expect(row('Tangram')).toContainText('3Mix numbers');
    await expect(row('Tangram')).toContainText('2:00');
  });
  const made = ((await app.api('GET', '/earnings')) as { name: string; items: object[] }[]).find((e) => e.name === 'Mixed up')!;
  expect(made.items).toEqual([
    expect.objectContaining({ timeMultiplierPct: 200 }),
    expect.objectContaining({ weight: 3, timeMultiplierPct: 50 }),
    expect.objectContaining({ gameId: id('Scale Balancer'), timeMultiplierPct: 300 }),
  ]);
  expect(made.items[2]).not.toHaveProperty('weight');
});
