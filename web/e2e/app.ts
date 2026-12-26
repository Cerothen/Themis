import { test as base, expect, type Page } from '@playwright/test';

/** Helpers that read like what a person does. */
export class Themis {
  constructor(readonly page: Page) {}

  button = (name: string | RegExp) => this.page.getByRole('button', { name });
  dialog = () => this.page.getByRole('dialog').last();

  async signIn(user = 'demo') {
    await this.page.goto('/login');
    await this.page.getByLabel('Username').fill(user);
    await this.page.locator('input[type=password]').fill('demo-demo-demo');
    await this.page.keyboard.press('Enter');
    await this.page.waitForURL('**/dashboard');
  }

  tab = (name: string) => this.dialog().getByRole('tab', { name }).first().click();

  /** Opens every tab of the editor in turn, those inside a group too. */
  async everyTab(look: (name: string) => Promise<void>) {
    const main = this.dialog().getByRole('tablist').first().getByRole('tab');
    const inner = this.dialog().locator('[data-inner]').getByRole('tab');
    for (let i = 0; i < await main.count(); i++) {
      await main.nth(i).click();
      const group = await main.nth(i).innerText();
      const n = await inner.count();
      if (!n) await look(group);
      for (let j = 0; j < n; j++) {
        await inner.nth(j).click();
        await look(`${group} › ${await inner.nth(j).innerText()}`);
      }
    }
  }

  /** Saves the open editor; it closes when the server took it. */
  async save() {
    await this.dialog().getByRole('button', { name: 'Save', exact: true }).click();
    await expect(this.page.getByRole('dialog')).toHaveCount(0);
  }

  /** New item on a list page: open the editor, name it, fill the rest, save, see it listed. */
  async create(path: string, what: string, name: string, fill?: () => Promise<void>) {
    await this.page.goto(path);
    await this.button(`New ${what}`).click();
    await this.dialog().getByRole('textbox', { name: 'Name', exact: true }).first().fill(name);
    await fill?.();
    await this.save();
    await expect(this.page.getByText(name, { exact: true }).first()).toBeVisible();
  }

  async pick(label: string | RegExp, option: string | RegExp) {
    await this.page.getByRole('combobox', { name: label }).click();
    await this.page.getByRole('option', { name: option }).first().click();
  }

  /** Runs in the page with its sign-in, like the app's own requests. */
  api = (method: string, path: string, body?: unknown) =>
    this.page.evaluate(async ([m, p, b]) => {
      const r = await fetch('/api/v1' + p, { method: m as string, headers: { 'Content-Type': 'application/json' }, body: b ? JSON.stringify(b) : undefined });
      const text = await r.text();
      return text ? JSON.parse(text) : null;
    }, [method, path, body] as const);
}

/**
 * A signed-in page. Every test also fails on an error in the page, in the console, or in an
 * answer of the server, unless the test expects it (`allow`).
 */
export const test = base.extend<{ app: Themis; allow: RegExp[] }>({
  // eslint-disable-next-line no-empty-pattern -- Playwright reads the fixture names from the pattern
  allow: async ({}, use) => { 
    // Asking who is signed in before the sign-in, and an item that a test beside this one has open.
    await use([/^401 GET \/api\/v1\/me$/, /^409 POST \/api\/v1\/locks$/]);
  },
  app: async ({ page, allow }, use) => {
    const errors: string[] = [];
    page.on('pageerror', (e) => errors.push(`page: ${e.message}`));
    page.on('console', (m) => { if (m.type() === 'error' && !m.text().startsWith('Failed to load resource')) errors.push(`console: ${m.text()}`); });
    // The branding test, which runs beside the others, takes its pictures away again.
    page.on('response', (r) => { if (r.status() >= 400 && !/\/branding\/(background|logo|wordmark)/.test(r.url())) errors.push(`${r.status()} ${r.request().method()} ${new URL(r.url()).pathname}`); });
    const app = new Themis(page);
    await app.signIn();
    await use(app);
    expect(errors.filter((e) => !allow.some((a) => a.test(e)))).toEqual([]);
  },
});
export { expect };
