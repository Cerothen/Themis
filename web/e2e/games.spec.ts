import { execFileSync } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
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
    await row.getByRole('button').last().click();
    await page.getByRole('menuitem', { name: 'Try' }).click();
    await expect(page.getByText(/^(Solved|Passed|Failed:.*)/).first()).toBeVisible({ timeout: 25_000 });
    await expect(page.getByText(/^Failed:/)).toHaveCount(0);
  });
});

test('every game can be tried', async ({ app, page }) => {
  await page.goto('/learning/games');
  await page.getByRole('row', { name: /Missing number/ }).getByRole('button').last().click();
  await page.getByRole('menuitem', { name: 'Try' }).click();
  await expect(app.dialog().getByText('Ready')).toBeVisible();
  const task = app.dialog().frameLocator('iframe').locator('.stage');
  await expect(task).not.toBeEmpty();
  const before = await task.textContent();
  await app.dialog().getByLabel('Seed').fill('12345');
  await expect(task).not.toHaveText(before!);
});

test('a played round is replayed as the child had it', async ({ app, page }) => {
  await page.goto('/reports/learning');
  const row = page.getByRole('row', { name: /Arithmetic.*Wrong/ }).first();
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
