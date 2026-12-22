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
