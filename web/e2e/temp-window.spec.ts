import { expect, test } from './app';

/** A limited window for a while says for itself whether the child may earn and spend banked time. */
test('banked time in a limited window is the parent\'s choice', async ({ app, page }) => {
  const child = (await app.api('POST', '/children', { name: 'While One', grade: '3', arcade: [], avatarKind: 'symbol', avatarSymbol: '', reducedMotion: false, colorblindMode: false, highContrast: false })) as { id: string };
  const windows = () => app.api('GET', `/children/${child.id}/temp-windows`);
  await page.goto(`/children?open=child:${child.id}`);
  await app.tab('Time');
  const earn = app.dialog().getByRole('switch', { name: 'Can earn time with questions' });
  const bank = app.dialog().getByRole('switch', { name: 'Banked time may be spent here' });
  await expect(bank).toHaveCount(0);
  await app.pick('Access', 'Time limited');
  await expect(bank).not.toBeChecked();
  await app.button('Start now').click();
  await expect.poll(windows).toMatchObject([{ mode: 'time_limited', earningAllowed: false, allowBank: false }]);

  await earn.click({ force: true });
  await expect(app.dialog().getByText('banked time cannot be spent in this window')).toBeVisible();
  await bank.click({ force: true });
  await expect(app.dialog().getByText('banked time cannot be spent in this window')).toHaveCount(0);
  await app.dialog().getByText('Change the rules for a while').scrollIntoViewIfNeeded();
  await page.screenshot({ path: 'test-results/temp-window.png' });
  await app.button('Start now').click();
  await expect.poll(windows).toMatchObject([{ mode: 'time_limited', earningAllowed: true, allowBank: true }]);
  await app.api('DELETE', `/children/${child.id}`);
});
