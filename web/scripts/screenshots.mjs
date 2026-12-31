// Takes the pictures of the help (docs/guide/images) from the real app with made-up data, so that
// they can be taken again after a change: `npm run screenshots [name ...]`. Needs ../dist/themis
// with the current web app, and for the pictures of the device app the screens that its own tests
// draw (agents/android `:app:testDebugUnitTest`, agents/windows/ui `npx playwright test`).
import { chromium } from '@playwright/test';
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { DatabaseSync } from 'node:sqlite';
import { fileURLToPath } from 'node:url';
import { parse } from 'yaml';

const root = join(dirname(fileURLToPath(import.meta.url)), '../..');
const only = process.argv.slice(2);
const wanted = (name) => !only.length || only.includes(name);
const out = (name) => join(root, 'docs/guide/images', `${name}.webp`);
const binary = process.env.THEMIS_BINARY ?? join(root, 'dist/themis');
const port = process.env.PORT ?? '18993', base = `http://127.0.0.1:${port}`;
const data = mkdtempSync(join(tmpdir(), 'help-'));

execFileSync(binary, ['demo', '--data-dir', data]);
const now = Date.now(), iso = (minutes = 0) => new Date(now + minutes * 60_000).toISOString();

/** What a device would have reported, which no parent can type in. */
function reported() {
  const db = new DatabaseSync(join(data, 'themis.db'));
  const run = (sql, ...args) => db.prepare(sql).run(...args);
  const id = (table, name) => db.prepare(`SELECT id FROM ${table} WHERE name = ?`).get(name).id;
  const tablet = id('device', 'Kitchen tablet'), pc = id('device', 'Study computer'), alex = id('child', 'Alex'), sam = id('child', 'Sam');
  run(`UPDATE device SET manufacturer = 'Samsung', model = 'Galaxy Tab A9+', os_version = '15', sdk = 35, agent_version = 'd26.12.230326', web_engine = 131, control_tier = 'device_owner', timezone = 'America/Toronto', battery = 76, last_rules_at = ?, last_upload_at = ? WHERE id = ?`, iso(-3), iso(-1), tablet);
  run(`UPDATE device SET manufacturer = 'Lenovo', model = 'ThinkCentre', os_version = '11', agent_version = 'w26.12.220942', control_tier = 'device_owner', timezone = 'America/Toronto' WHERE id = ?`, pc);
  const apps = [['org.example.video', 'Clip Theater', 0, 'video'], ['org.example.draw', 'Paint Box', 0, 'image'], ['org.example.blocks', 'Block Builder', 0, 'game'], ['org.example.browser', 'Browser', 0, ''], ['org.example.reader', 'Story Reader', 0, 'news'], ['org.example.camera', 'Camera', 1, 'image'], ['org.example.music', 'Music', 0, 'audio']];
  for (const [p, label, system, category] of apps) {
    run('INSERT OR REPLACE INTO app (package_name, label, is_system, category) VALUES (?, ?, ?, ?)', p, label, system, category);
    run(`INSERT OR REPLACE INTO device_app (device_id, package_name, version) VALUES (?, ?, '4.2')`, tablet, p);
  }
  run(`INSERT INTO device_now (device_id, child_id, state, remaining_seconds, banked_seconds, used_seconds, package_name, reported_at) VALUES (?, ?, 'limited', 2520, 600, 4680, 'org.example.draw', ?)`, tablet, alex, iso());
  run(`INSERT INTO device_now (device_id, child_id, state, remaining_seconds, used_seconds, package_name, reported_at) VALUES (?, ?, 'limited', 4260, 2940, '', ?)`, pc, sam, iso());
  let n = 0;
  for (const [day, domain, queries, blocked] of [[0, 'videos.example.com', 84, 0], [0, 'ads.example.net', 61, 61], [1, 'school.example.org', 40, 0], [1, 'games.example.com', 33, 0], [2, 'tracker.example.net', 25, 25]]) run('INSERT INTO dns_daily (device_id, child_id, day, domain, queries, blocked) VALUES (?, ?, ?, ?, ?, ?)', tablet, alex, iso(-1440 * day).slice(0, 10), domain, queries, blocked);
  for (const url of ['https://school.example.org/homework/week-51', 'https://videos.example.com/watch/how-volcanoes-work', 'https://games.example.com/chess']) run('INSERT INTO web_visit (id, child_id, device_id, device_seq, url, host, browser, visited_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)', `visit${n}`, alex, tablet, 9000 + n, url, new URL(url).host, 'Browser', iso(-37 * ++n));
  for (const [number, direction, seconds] of [['555-0142', 'incoming', 312], ['555-0187', 'blocked', 0], ['555-0110', 'outgoing', 95]]) run('INSERT INTO call_log (id, device_id, device_call_id, child_id, number, direction, started_at, duration_s) VALUES (?, ?, ?, ?, ?, ?, ?, ?)', `call${n}`, tablet, n, alex, number, direction, iso(-61 * ++n), seconds);
  run(`INSERT INTO time_ledger (id, child_id, device_id, kind, seconds, occurred_at, device_seq) VALUES ('l1', ?, ?, 'used', 5400, ?, 9001), ('l2', ?, ?, 'withdrawn', 600, ?, 9002)`, alex, tablet, iso(-90), alex, tablet, iso(-80));
  for (const [i, os, version, on] of [[4, 'android', 'd26.12.230326', 0], [3, 'windows', 'w26.12.220942', 1], [2, 'android', 'd26.12.221347', 1], [1, 'android', 'd26.12.200915', 0]]) run(`INSERT INTO agent_package (id, name, created_at, os, version, version_code, min_sdk, sha256, size, is_default) VALUES (?, ?, ?, ?, ?, ?, 26, ?, 34567890, ?)`, `pkg${i}`, version, iso(-1440 * (5 - i)), os, version, i, String(i).repeat(64), on);
  for (const [i, os, name, file, pkg, version, args, size, on] of [[1, 'android', 'Story Reader', 'story-reader.apk', 'org.example.reader', '4.2', '', 23, 0], [2, 'android', 'Story Reader', 'story-reader-5.apk', 'org.example.reader', '5.0', '', 24, 1], [3, 'android', 'Number Garden', 'number-garden.xapk', 'org.example.numbers', '2.1', '', 61, 1], [4, 'windows', 'Paint Box', 'paintbox-setup.exe', 'paintbox.exe', '7.3', '/S', 88, 1]])
    run(`INSERT INTO app_file (id, name, created_at, os, file_name, package_name, version, arguments, sha256, size, is_active) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, `file${i}`, name, iso(-1440 * (6 - i)), os, file, pkg, version, args, String(i).repeat(64), size * 1e6, on);
  run(`INSERT INTO app_file (id, name, created_at, os, source, store_id, package_name, is_active) VALUES ('file5', 'Star Map', ?, 'android', 'play', 'org.example.stars', 'org.example.stars', 1)`, iso(-300));
  db.close();
}
reported();

const server = spawn(binary, ['serve', '--data-dir', data], { env: { ...process.env, THEMIS_LISTEN_ADDRESS: `127.0.0.1:${port}`, THEMIS_UPDATES_RELEASES_URL: '' }, stdio: 'ignore' });
const browser = await chromium.launch(process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {});
const failed = [];
try {
  for (let i = 0; i < 100; i++) if (await fetch(`${base}/healthz`).then((r) => r.ok, () => false)) break; else await new Promise((r) => { setTimeout(r, 100); });
  const context = await browser.newContext({ baseURL: base, viewport: { width: 1180, height: 760 }, deviceScaleFactor: 2, colorScheme: 'light', locale: 'en-CA', timezoneId: 'America/Toronto', reducedMotion: 'reduce' });
  const page = await context.newPage();
  page.setDefaultTimeout(4000);
  // A drawn map: pictures in the guide shouldn't depend on somebody else's map.
  await page.route(/\/\d+\/\d+\/\d+\.png/, (r) => {
    const [x, y] = r.request().url().match(/\/(\d+)\/(\d+)\.png/).slice(1).map(Number);
    const lines = [40, 120, 200].map((p) => `<path d="M0 ${p}H256M${p + (y % 2) * 12} 0V256" stroke="#fff" stroke-width="${p === 120 ? 14 : 7}"/>`).join('');
    return r.fulfill({ contentType: 'image/svg+xml', body: `<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256"><path fill="#e8ece6" d="M0 0h256v256H0z"/>${(x + y) % 3 ? '' : '<rect x="130" y="130" width="62" height="60" rx="8" fill="#c3dfb6"/>'}${lines}</svg>` });
  });

  const encoder = await context.newPage();
  /** Keeps a PNG as WebP, no wider than the help shows it. */
  async function keep(name, png, width = 1600, part = 1) {
    const url = await encoder.evaluate(async ([b64, max, part]) => {
      const img = new Image(); img.src = `data:image/png;base64,${b64}`; await img.decode();
      const k = Math.min(1, max / img.width), c = new OffscreenCanvas(Math.round(img.width * k), Math.round(img.height * k * part)), g = c.getContext('2d');
      g.imageSmoothingQuality = 'high'; g.drawImage(img, 0, 0, c.width, Math.round(img.height * k));
      const buf = new Uint8Array(await (await c.convertToBlob({ type: 'image/webp', quality: 0.82 })).arrayBuffer());
      let s = ''; for (const b of buf) s += String.fromCharCode(b);
      return btoa(s);
    }, [png.toString('base64'), width, part]);
    writeFileSync(out(name), Buffer.from(url, 'base64'));
  }
  await encoder.goto(`${base}/healthz`);

  // What no made-up family can have: devices that are connected, a newer release, a list that was fetched.
  const change = (path, f) => page.route(path, async (r) => { if (r.request().method() !== 'GET') return r.continue(); const a = await r.fetch(); return r.fulfill({ response: a, json: f(await a.json()) }); });
  await change('**/api/v1/live', (l) => { l.devices.forEach((d) => { d.connection = 'online'; }); return l; });
  await change('**/api/v1/domain-groups/*', (g) => ({ ...g, lastError: '', lastRefreshedAt: iso(-200) }));
  const release = (version, published, notes) => ({ version, prerelease: true, url: 'https://example.org', notes, published });
  await page.route('**/api/v1/updates', (r) => r.fulfill({ json: { current: 's26.12.201200', available: true, agents: { version: 's26.12.201200', systems: ['android', 'windows'], available: true, running: false }, checkedAt: iso(-20), install: { how: 'helper' }, settings: { mode: 'notify', previews: true, intervalHours: 24 }, latest: release('s26.12.221200', iso(-900), '- Built-in help\n- Faster reports'), releases: [release('s26.12.221200', iso(-900), '- Built-in help\n- Faster reports'), release('s26.12.201200', iso(-4000), '- New games')] } }));

  const settle = async () => { await page.waitForLoadState('networkidle', { timeout: 1500 }).catch(() => {}); await page.waitForTimeout(350); };
  /** `go` brings the page to what the picture shows and may return the part to take. */
  async function shot(name, go) {
    if (!wanted(name)) return;
    try {
      const part = await go();
      await settle();
      await page.evaluate((from) => { // an address that looks like a family's own
        const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
        while (w.nextNode()) if (w.currentNode.data.includes(from)) w.currentNode.data = w.currentNode.data.replaceAll(from, 'https://themis.example.com');
      }, base);
      await keep(name, await (part ?? page).screenshot({ animations: 'disabled' }));
    } catch (e) { failed.push(`${name}: ${String(e).split('\n')[0]}`); }
    // Whatever is open closes without asking.
    await page.goto('about:blank');
  }
  const button = (name) => page.getByRole('button', { name, exact: true });
  const dialog = () => page.getByRole('dialog').last();
  const tab = async (name) => dialog().getByRole('tab', { name }).first().click();
  const open = (path, item) => async () => {
    await page.goto(path);
    await page.locator('tr', { hasText: item }).first().getByRole('button', { name: /^(Edit|Open)/ }).first().click();
    await dialog().waitFor();
  };
  const at = (path, inTab) => async () => {
    await page.goto(path);
    if (inTab) await page.getByRole('tab', { name: inTab }).first().click();
  };
  const then = (...steps) => async () => { let r; for (const s of steps) r = await s(); return r; };
  const plain = async (name, path) => shot(name, at(path));

  await shot('login', at('/login'));
  await page.goto('/login');
  await page.getByLabel('Username').fill('demo');
  await page.locator('input[type=password]').fill('demo-demo-demo');
  await page.keyboard.press('Enter');
  await page.waitForURL('**/dashboard');
  await page.evaluate(seed, execFileSync('tar', ['-c', '-C', join(root, 'docs/examples/custom-game/hop'), '.']).toString('base64'));

  await plain('dashboard', '/dashboard');
  if (wanted('setup')) {
    const state = async (s) => { await page.goto('/dashboard'); await page.evaluate((state) => fetch('/api/v1/setup', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ state }) }), s); };
    await state('new');
    await shot('setup', then(at('/dashboard'), () => button('Start with examples').waitFor()));
    await state('done');
  }
  await plain('children', '/children');
  await shot('child-time', then(open('/children', 'Alex'), () => tab('Time')));
  await plain('requests', '/children/requests');
  await shot('chore', open('/children/chores', 'Empty the dishwasher'));
  await plain('devices', '/devices');
  for (const [name, label] of [['device-status', 'Status'], ['device-rules', 'Rules'], ['device-actions', 'Actions'], ['device-screen', 'Screen']]) await shot(name, then(open('/devices', 'Kitchen tablet'), () => tab(label)));
  await shot('device-apps', then(open('/devices', 'Kitchen tablet'), () => tab('Apps'), () => page.getByText('Not installed').first().waitFor(), () => page.getByText('Always installed', { exact: true }).evaluate((e) => { e.scrollIntoView(); })));
  await plain('software', '/software');
  await shot('add-device', then(at('/devices'), () => button('Add device').click(), () => button('Create a code').click()));
  await shot('policy-editor', then(open('/policies', 'School child'), () => tab('Time')));
  if (wanted('policy-triggers')) {
    await page.goto('/policies');
    await page.evaluate(() => fetch('/api/v1/policies', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: 'In the car', color: '#e8590c', kind: 'child', settings: {}, items: [],
      triggers: { op: 'any', items: [{ kind: 'bluetooth_connected', name: 'Family car', address: '00:11:22:AA:BB:CC' }, { op: 'all', items: [{ kind: 'bluetooth_seen', name: 'Car beacon', address: '00:11:22:AA:BB:DD' }, { kind: 'no_internet' }] }] } }) }));
  }
  await shot('policy-triggers', then(open('/policies', 'In the car'), () => tab('Triggers')));
  await shot('policy-home', then(open('/policies', 'School child'), () => tab('Apps'), () => tab('Home screen'), () => page.getByText('No time left').click()));
  await shot('policy-import', then(at('/policies'), () => button('Import or use a template').click()));
  await shot('software-group', then(open('/groups', 'Video apps'), () => tab('Apps')));
  await shot('hardware-group', open('/groups/hardware', 'Nothing risky'));
  await shot('domain-group', then(open('/groups/domains', 'Ads and trackers'), () => tab('Self-updating')));
  await shot('schedule', open('/groups/schedules', "Little kids' week"));
  await shot('holiday', open('/groups/holidays', 'Winter break'));
  await shot('place', then(open('/groups/places', 'School'), () => page.waitForTimeout(500)));
  await plain('games', '/learning');
  await shot('try-game', then(at('/learning'), () => page.locator('tr', { hasText: 'Scale Balancer' }).first().getByRole('button', { name: 'Try' }).click(), () => page.waitForTimeout(2500)));
  await shot('earning', then(open('/learning/earning', 'Easier games'), () => tab('Rewards')));
  if (wanted('earning-mix') || wanted('earning-preview')) {
    await page.goto('/learning');
    await page.evaluate(async () => {
      const call = async (path, body) => (await fetch(`/api/v1${path}`, body && { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })).json();
      const games = await call('/games');
      const group = async (name, color, names) => (await call('/game-groups', { name, color, games: names.map((n) => ({ gameId: games.find((g) => g.name === n).id })) })).id;
      const reading = await group('Reading', '#2f9e44', ['Word Forge', 'Spelling']);
      const hard = await group('Hard games', '#e8590c', ['Spelling', 'Scale Balancer', 'Tangram']);
      const { id, usedBy, ...starter } = (await call('/earnings')).find((e) => e.name === 'Easier games');
      await call('/earnings', { name: 'Weekend earning', ...Object.fromEntries(Object.entries(starter).filter(([k]) => !/^(name|created|updated|\$)/.test(k))),
        items: [{ gameGroupId: reading, timeMultiplierPct: 200 }, { gameGroupId: hard, gradeOffset: 1, timeMultiplierPct: 300 }, { gameId: games.find((g) => g.name === 'Tangram').id, weight: 3 }] });
    });
  }
  await shot('earning-mix', then(open('/learning/earning', 'Weekend earning'), () => tab('Question mix')));
  await shot('earning-preview', then(open('/learning/earning', 'Weekend earning'), () => tab('Preview'), () => page.locator('tr', { hasText: 'Spelling' }).waitFor()));
  await plain('custom-games', '/learning/customGames');
  // The sample use of a day is there from the afternoon on, so the day before is shown.
  await shot('report-usage', async () => {
    await page.goto('/reports');
    const day = iso(-1440).slice(0, 10);
    for (const label of ['From', 'To']) await page.getByLabel(label, { exact: true }).fill(day);
    await page.waitForLoadState('networkidle');
  });
  await plain('report-activity', '/reports/activity');
  await plain('report-learning', '/reports/learning');
  await shot('report-policy', async () => {
    await page.goto('/reports/policy');
    for (const [label, option] of [['Device', 'Kitchen tablet'], ['Child', 'Alex']]) { await page.getByRole('combobox', { name: label }).click(); await page.getByRole('option', { name: option }).first().click(); }
    await page.getByLabel('App', { exact: true }).first().fill('org.example.video');
    await button('Check').click();
    await page.getByText('Effective settings').waitFor();
  });
  await plain('server-settings', '/settings');
  await plain('updates', '/settings/updates');
  await plain('users', '/settings/users');
  await shot('group', then(open('/settings/users', 'Grandparents'), () => tab('Permissions')));
  await plain('sign-in-settings', '/settings/sign-in');
  await plain('branding', '/settings/branding');
  await plain('notifications', '/settings/notifications');
  await shot('notify-target', then(at('/settings/notifications'), () => button('Add target').click()));
  await plain('agents', '/settings/agents');
  await shot('agents-signing', async () => { await page.goto('/settings/agents'); const card = page.getByRole('group', { name: 'App signing' }); await card.waitFor(); return card; });
  await plain('activity-log', '/settings/audit');
  const personal = async () => { await page.goto('/dashboard'); await page.getByRole('button', { name: /Demo parent|Account/ }).first().click(); await page.getByRole('menuitem', { name: 'Personal settings' }).click(); };
  await shot('personal', personal);
  await shot('tokens', then(personal, () => tab('Access tokens')));

  // Games at the size of a small tablet, without the web app around them.
  for (const { key, name } of parse(readFileSync(join(root, 'shared/games/registry.yaml'), 'utf8')).games) {
    await shot(`game-${key}`, async () => {
      await page.goto('/learning');
      await page.locator('tr', { has: page.getByText(name, { exact: true }) }).first().getByRole('button', { name: 'Try' }).click();
      await dialog().getByRole('combobox', { name: 'Grade' }).click();
      await page.getByRole('option', { name: 'G3', exact: true }).click();
      await dialog().getByRole('textbox', { name: 'Seed' }).fill('7');
      const frame = dialog().locator('iframe');
      await frame.waitFor();
      await page.waitForTimeout(1500);
      return frame;
    });
  }

  /** The part of a tall phone screen that has something on it. */
  const android = join(root, 'agents/android/app/build/screens'), windows = join(root, 'agents/windows/ui/test-results/shots');
  const app = {
    'app-home': [android, 'en-home', 0.76], 'app-blocked': [android, 'blocked', 0.6], 'app-ask': [android, 'en-ask', 0.45], 'app-chores': [android, 'en-chores', 0.45], 'app-bank': [android, 'en-bank', 0.45],
    'app-home-screen': [android, 'home-1280x800'], 'app-games': [android, 'games-tablet'], 'app-sign-in': [android, 'picker', 0.45], 'app-privacy': [android, 'en-privacy', 0.95],
    'app-admin': [windows, 'admin'], 'app-earning': [windows, 'play'], 'app-revoked': [windows, 'clicked-through'], 'windows-home': [windows, 'home'], 'windows-time-up': [windows, 'cover'], 'windows-setup': [windows, 'setup'],
  };
  for (const [name, [folder, file, part]] of Object.entries(app)) {
    if (!wanted(name)) continue;
    const f = join(folder, `${file}.png`);
    if (existsSync(f)) await keep(name, readFileSync(f), 1280, part); else failed.push(`${name}: no ${f}`);
  }
} finally {
  await browser.close();
  server.kill();
  rmSync(data, { recursive: true, force: true });
}
if (failed.length) { console.error(failed.join('\n')); process.exitCode = 1; }

/** Runs in the page: the things parents would have made. */
async function seed(game) {
  const api = async (method, path, body) => {
    const r = await fetch(`/api/v1${path}`, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) });
    if (!r.ok) throw new Error(`${method} ${path}: ${r.status} ${await r.text()}`);
    return r.status === 204 ? null : r.json();
  };
  const make = async (path, body) => (await api('POST', path, { note: '', color: '', ...body })).id;
  const list = async (path) => { const r = await api('GET', path); return r.items ?? r; };
  const upload = await fetch('/api/v1/custom-games', { method: 'POST', headers: { 'Content-Type': 'application/octet-stream' }, body: Uint8Array.from(atob(game), (c) => c.charCodeAt(0)) });
  if (!upload.ok) throw new Error(`game: ${upload.status} ${await upload.text()}`);
  const target = { config: {}, enabled: true, quietStart: '22:00', quietEnd: '07:00', minUrgency: 'low', global: true, events: ['time.requested', 'chore.ticked', 'call.emergency'] };
  await api('POST', '/notify/targets', { ...target, name: 'Parents on Telegram', service: 'telegram', config: { token: '1:made-up', chat_ids: '1' } });
  const children = await list('/children'), alex = children.find((c) => c.name === 'Alex').id;
  const { policy } = await api('POST', '/policies/import', { template: 'little-kids' }).then((r) => ({ policy: r }));
  void policy;
  const video = await make('/software-groups', { name: 'Video apps', os: 'android', color: '#e8590c', packages: [{ packageName: 'org.example.video' }, { packageName: 'org.example.music' }] });
  const learn = await make('/software-groups', { name: 'School apps', os: 'android', color: '#2f9e44', packages: ['org.example.reader', 'org.example.numbers', 'org.example.stars'].map((packageName) => ({ packageName })) });
  const tablet = (await list('/devices')).find((d) => d.name === 'Kitchen tablet').id;
  await api('POST', '/locks', { kind: 'device', id: tablet, takeOver: false });
  await api('PUT', `/devices/${tablet}/software-groups`, { softwareGroupIds: [learn] });
  await api('DELETE', `/locks/device/${tablet}`).catch(() => {});
  await make('/hardware-groups', { name: 'Nothing risky', os: 'android', features: [{ featureId: 'camera', action: 'allow' }, { featureId: 'usb_file_transfer', action: 'block' }, { featureId: 'tethering', action: 'block' }] });
  await make('/wifi-groups', { name: 'Home', networks: [{ ssid: 'Our house', action: 'add', security: 'wpa2_wpa3', hidden: false, autoJoin: true, password: 'made-up-password' }] });
  const ads = await make('/domain-groups', { name: 'Ads and trackers', sourceUrl: 'https://lists.example.org/hosts.txt', sourceFormat: 'hosts', refreshHours: 24, domains: [{ domain: 'ads.example.net' }] });
  await make('/phone-groups', { name: 'Family', numbers: [{ number: '555-0142', label: 'Grandma' }] });
  await make('/holidays', { name: 'Winter break', startDate: '2026-12-21', endDate: '2027-01-01', behavior: 'as_day', weekday: 6 });
  const schedules = await list('/schedules');
  const school = await make('/policies', { name: 'School child', kind: 'child', color: '#1971c2', settings: { 'time.daily_limit_minutes': 120, 'time.allow_requests': true, 'web.safe_search': true, 'web.network_mode': 'dns_filter' }, items: [
    { kind: 'schedule', scheduleId: schedules[0].id, action: '', limitMinutes: 0 }, { kind: 'software', softwareGroupId: video, action: 'limit', limitMinutes: 30 }, { kind: 'domain', domainGroupId: ads, action: 'deny', limitMinutes: 0 }] });
  await api('POST', '/locks', { kind: 'child', id: alex, takeOver: false });
  await api('PUT', `/children/${alex}/policies`, { policyIds: [school] });
  await api('DELETE', `/locks/child/${alex}`).catch(() => {});
  await make('/chores', { name: 'Empty the dishwasher', rewardSeconds: 900, days: 31, kind: 'repeat', children: children.map((c) => ({ childId: c.id })) });
  await make('/groups', { name: 'Grandparents', idpClaim: '', rules: [{ permission: 'children.view', effect: 'allow' }, { permission: 'requests.decide', effect: 'allow' }], children: [{ childId: alex }], devices: (await api('GET', '/devices')).filter((d) => d.name === 'Kitchen tablet').map((d) => ({ deviceId: d.id })) });
}
