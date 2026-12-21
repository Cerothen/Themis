import { describe, expect, it } from 'vitest';
import { fill, isOwner, looksFailed, parseAccounts, parseUsers, setupCommands } from './adbSetup';

describe('adb setup helpers', () => {
  it('fills the package into the shared commands', () => {
    expect(fill('dpm set-device-owner {{package}}/x', 'a.b')).toBe('dpm set-device-owner a.b/x');
    expect(setupCommands()[0].command).toContain('io.github.cerothen.themis/io.github.cerothen.themis.agent.AdminReceiver');
  });
  it('lists accounts once each', () => {
    const out = `Accounts: 2
    Account {name=kid@example.com, type=com.google}
    Account {name=kid, type=com.samsung.android.mobileservice}
  RegisteredServicesCache: 4 services
    Account {name=kid@example.com, type=com.google}`;
    expect(parseAccounts(out)).toEqual(['kid@example.com (com.google)', 'kid (com.samsung.android.mobileservice)']);
    expect(parseAccounts('Accounts: 0')).toEqual([]);
  });
  it('counts users and finds the owner', () => {
    expect(parseUsers('Users:\n\tUserInfo{0:Owner:c13} running\n\tUserInfo{10:Work:30}')).toBe(2);
    expect(isOwner('Device Owner: \n  admin=ComponentInfo{io.github.cerothen.themis/io.github.cerothen.themis.agent.AdminReceiver}', 'io.github.cerothen.themis')).toBe(true);
    expect(isOwner('No device owner.', 'io.github.cerothen.themis')).toBe(false);
  });
  it('spots failed commands', () => {
    expect(looksFailed("java.lang.IllegalStateException: Not allowed to set the device owner because there are already some accounts on the device")).toBe(true);
    expect(looksFailed('Success: Device owner set to package ComponentInfo{...}')).toBe(false);
    expect(looksFailed('')).toBe(false);
  });
});
