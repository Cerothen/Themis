import { expect, test, type Page } from '@playwright/test';
import { Themis } from './app';

/**
 * Someone whose group allows only a little uses the whole app. Nothing they can reach may ask the
 * server for something it refuses: a guard such as fail2ban would block them for it.
 */
const PAGES = ['dashboard', 'children', 'devices', 'software', 'policies', 'groups', 'learning', 'reports', 'settings'];
const RELATIVE = ['audit.view', 'children.time', 'children.view', 'chores.manage', 'devices.control', 'devices.pin', 'devices.screen', 'devices.view', 'reports.view'];
/** Name, permissions, and for how many children and devices they count (all when left out). */
const KINDS: [string, string[], number?, number?][] = [
  ['nothing', []],
  ['view', ['children.view', 'devices.view']],
  ['time', ['children.view', 'children.time', 'requests.decide', 'chores.manage', 'devices.view', 'devices.command']],
  ['relative', RELATIVE],
  ['relative-one-child', RELATIVE, 1, 0],
  ['relative-one-device', RELATIVE, 0, 1],
  ['relative-one-each', RELATIVE, 1, 1],
  ['screen', ['children.view', 'devices.view', 'devices.screen', 'devices.control', 'reports.view']],
  ['policies', ['policies.view', 'primitives.edit']],
  ['learning', ['learning.edit']],
  ['install', ['devices.install', 'devices.enroll', 'agents.manage']],
];

/** Opens every page and tab, and the first item of each list with all of its tabs. */
async function walk(page: Page) {
  for (const path of PAGES) {
    await page.goto(`/${path}`);
    await page.getByRole('main').waitFor();
    await page.waitForLoadState('networkidle');
    const tabs = page.getByRole('main').getByRole('tab');
    for (let i = 0; i < Math.max(1, await tabs.count()); i++) {
      if (await tabs.count()) await tabs.nth(i).click();
      await page.waitForLoadState('networkidle');
      const open = page.locator('tbody tr').first().getByRole('button', { name: /^(Open|Edit)$/ });
      if (!(await open.isVisible())) continue;
      await open.click();
      const inside = page.getByRole('dialog').last().getByRole('tab');
      await inside.first().waitFor({ timeout: 1000 }).catch(() => {}); // a short form has none
      for (let j = 0; j < await inside.count(); j++) {
        await inside.nth(j).click();
        await page.waitForTimeout(150);
      }
      // Gone already when another test deleted the item meanwhile.
      if (await page.getByRole('dialog').count()) await page.getByRole('dialog').last().getByRole('button', { name: 'Close' }).first().click();
    }
  }
}

for (const [name, perms, kids, tablets] of KINDS) {
  test(`with the permissions "${name}" nothing is refused`, async ({ browser }) => {
    test.setTimeout(90_000);
    const admin = new Themis(await (await browser.newContext()).newPage());
    await admin.signIn();
    const children = (await admin.api('GET', '/children')) as { id: string }[];
    const devices = (await admin.api('GET', '/devices')) as { id: string }[];
    const group = await admin.api('POST', '/groups', { name: `limited-${name}`, idpClaim: '', rules: perms.map((permission) => ({ permission, effect: 'allow' })), children: children.slice(0, kids).map((c) => ({ childId: c.id })), devices: devices.slice(0, tablets).map((d) => ({ deviceId: d.id })) });
    await admin.api('POST', '/users/builtin', { username: `limited-${name}`, name, email: '', password: 'demo-demo-demo', isAdmin: false, groups: [group.id] });
    const page = await (await browser.newContext()).newPage();
    const refused: string[] = [];
    let asked = 0;
    const app = new Themis(page);
    await app.signIn(`limited-${name}`);
    page.on('request', () => asked++);
    // Another test may have the same item open.
    page.on('response', (r) => { if (r.status() >= 400 && r.status() !== 409) refused.push(`${r.status()} ${r.request().method()} ${new URL(r.url()).pathname} on ${new URL(page.url()).pathname}`); });
    await walk(page);
    expect(asked).toBeGreaterThan(20);
    expect([...new Set(refused)]).toEqual([]);
  });
}
