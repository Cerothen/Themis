import { expect, test } from './app';

test('a policy gets triggers in brackets, which survive saving, and is marked in the order', async ({ app, page }) => {
  const dialog = app.dialog;
  const applies = () => dialog().getByText('Applies while:').locator('..');
  await app.create('/policies', 'policy', 'In the car', async () => {
    await app.tab('Triggers');
    await dialog().getByText('Only when triggered').click();
    await dialog().getByRole('button', { name: 'Save', exact: true }).click();
    await expect(dialog().getByText('Add at least one trigger')).toBeVisible();

    const add = async (what: string, last = false) => {
      const b = dialog().getByRole('button', { name: 'Trigger', exact: true });
      await (last ? b.last() : b.first()).click();
      await page.getByRole('menuitem', { name: what }).click();
      await expect(page.getByRole('menuitem')).toHaveCount(0); // the menu fades out
    };
    await add('Connected to Bluetooth');
    await expect(applies()).toContainText('Connected to Bluetooth (not chosen)');
    await dialog().getByLabel('Bluetooth name').fill('Family car');
    await dialog().getByLabel('Bluetooth address').fill('nonsense');
    await dialog().getByRole('button', { name: 'Save', exact: true }).click();
    await expect(dialog().getByText('Enter an address such as')).toBeVisible();
    await dialog().getByLabel('Bluetooth address').fill('00-11-22-aa-bb-cc');
    await add('No internet connection');
    await expect(dialog().getByText('is enough by itself here')).toBeVisible();
    await dialog().getByRole('button', { name: 'AND/OR block' }).first().click();
    await add('Charging', true);
    await expect(applies()).toHaveText('Applies while: Connected to Bluetooth “Family car” OR No internet connection OR Charging');

    // The arrow takes an entry into the block below it, and dragging brings it out again.
    const row = (text: string) => dialog().getByRole('listitem').filter({ hasText: text }).last();
    await row('No internet connection').getByRole('button', { name: 'Move down' }).click();
    await expect(applies()).toHaveText('Applies while: Connected to Bluetooth “Family car” OR (No internet connection AND Charging)');
    await expect(dialog().getByText('is enough by itself here')).toHaveCount(0);
    await page.screenshot({ path: 'test-results/triggers.png' });
    const drag = async (from: string, to: string) => {
      const a = (await row(from).getByRole('button', { name: 'Drag to reorder' }).boundingBox())!;
      const b = (await row(to).boundingBox())!;
      await page.mouse.move(a.x + a.width / 2, a.y + a.height / 2);
      await page.mouse.down();
      await page.mouse.move(a.x + 30, a.y - 10, { steps: 4 });
      await page.mouse.move(b.x + 60, b.y + 2, { steps: 8 });
      await page.mouse.up();
      await page.waitForTimeout(100); // for 50 ms after a drag, dnd-kit swallows every click
    };
    await drag('Charging', 'Connected to Bluetooth');
    await expect(applies()).toHaveText('Applies while: Charging OR Connected to Bluetooth “Family car” OR No internet connection');
    await drag('Connected to Bluetooth', 'No internet connection');
    await expect(applies()).toHaveText('Applies while: Charging OR (Connected to Bluetooth “Family car” AND No internet connection)');
  });
  await expect(page.locator('tr', { hasText: 'In the car' }).getByText('Only when triggered')).toBeVisible();

  await page.locator('tr', { hasText: 'In the car' }).getByRole('button', { name: /^Edit/ }).click();
  await expect(dialog().getByRole('tab', { name: 'Time and schedules' })).toHaveAttribute('aria-selected', 'true');
  await app.tab('Triggers');
  await expect(dialog().getByLabel('Bluetooth address')).toHaveValue('00:11:22:AA:BB:CC');
  await dialog().getByText('Always', { exact: true }).click();
  await dialog().getByText('Only when triggered').click();
  await expect(applies()).toHaveText('Applies while: Charging OR (Connected to Bluetooth “Family car” AND No internet connection)');

  // What a device finds goes into the fields.
  await page.route('**/api/v1/devices/*/commands', (r) => (r.request().method() === 'POST' ? r.fulfill({ status: 201, json: { id: 'c1', kind: 'find_nearby', status: 'sent' } }) : r.fallback()));
  await page.route('**/api/v1/devices/*/commands/c1', (r) => r.fulfill({ json: { id: 'c1', kind: 'find_nearby', status: 'done', result: { bluetooth: [{ name: '', address: '00:00:00:00:00:01' }, { name: 'Van', address: '00:11:22:AA:BB:EE', connected: true }] } } }));
  await dialog().getByRole('button', { name: 'Find...' }).click();
  await page.getByRole('button', { name: 'Look now' }).click();
  await page.getByRole('button', { name: /^Van/ }).click();
  await expect(dialog().getByLabel('Bluetooth address')).toHaveValue('00:11:22:AA:BB:EE');

  // Networks in range go in by name only, each once.
  await page.route('**/api/v1/devices/*/commands', (r) => (r.request().method() === 'POST' ? r.fulfill({ status: 201, json: { id: 'c2', kind: 'find_nearby', status: 'sent' } }) : r.fallback()));
  await page.route('**/api/v1/devices/*/commands/c2', (r) => r.fulfill({ json: { id: 'c2', kind: 'find_nearby', status: 'done', result: { bluetooth: [], wifi: { name: 'Home', address: '00:00:00:00:00:01' }, networks: [{ name: 'Grandma', address: '00:00:00:00:00:02' }, { name: 'Home', address: '00:00:00:00:00:01' }, { name: 'Grandma', address: '00:00:00:00:00:03' }] } } }));
  await dialog().getByRole('button', { name: 'Trigger', exact: true }).first().click();
  await page.getByRole('menuitem', { name: 'Can see Wi-Fi' }).click();
  await dialog().getByRole('button', { name: 'Find...' }).last().click();
  await page.getByRole('button', { name: 'Look now' }).click();
  await expect(page.getByRole('button', { name: 'Grandma' })).toHaveCount(1);
  await page.screenshot({ path: 'test-results/triggers-networks.png' });
  await page.getByRole('button', { name: 'Grandma' }).click();
  await expect(applies()).toContainText('Can see Wi-Fi “Grandma”');
  await expect(dialog().getByLabel('Router address')).toHaveValue('');
  await dialog().getByRole('listitem').filter({ hasText: 'Can see Wi-Fi' }).last().getByRole('button', { name: 'Remove' }).click();
  await app.save();

  // In the order of a child it stands where it was put, with its mark.
  await app.create('/children', 'child', 'Trigger child', async () => {
    await app.tab('Rules');
    await app.button('Link').first().click();
    await page.getByRole('menuitem', { name: 'In the car' }).click();
    await expect(dialog().getByText('Waiting')).toBeVisible();
    await expect(dialog().getByText('Charging OR (Connected to Bluetooth “Van” AND No internet connection)')).toBeVisible();
  });

  // Nothing is cut off on a phone.
  await page.setViewportSize({ width: 390, height: 800 });
  await page.goto('/policies');
  await page.getByText('In the car', { exact: true }).first().click();
  await app.tab('Triggers');
  await page.screenshot({ path: 'test-results/triggers-phone.png' });
  expect(await dialog().evaluate((e) => [...e.querySelectorAll('*')].filter((x) => x.scrollWidth > x.clientWidth + 1 && getComputedStyle(x).overflowX === 'visible' && x.clientWidth > 0 && getComputedStyle(x).display !== 'inline').length)).toBe(0);
});
