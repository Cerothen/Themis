import { describe, expect, it } from 'vitest';
import { accessPoints, askForRoot, fill, isOwner, looksFailed, pairOverCable, parseAccounts, parseCopies, parseUsers, removeCopies, rootManager, setupCommands } from './adbSetup';

describe('adb setup helpers', () => {
  it('fills the package into the shared commands', () => {
    expect(fill('dpm set-device-owner {{package}}/x', 'a.b')).toBe('dpm set-device-owner a.b/x');
    expect(setupCommands('app.x.uid1')[0].command).toContain('app.x.uid1/io.github.cerothen.themis.agent.AdminReceiver');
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
    expect(parseUsers('Users:\n\tUserInfo{0:Owner:c13} running\n\tUserInfo{10:Work:30}')).toEqual([{ id: '10', name: 'Work' }]);
    expect(isOwner('Device Owner: \n  admin=ComponentInfo{io.github.cerothen.themis/io.github.cerothen.themis.agent.AdminReceiver}', 'io.github.cerothen.themis')).toBe(true);
    expect(isOwner('Device Owner: \n  admin=ComponentInfo{app.x.uid1/io.github.cerothen.themis.agent.AdminReceiver}', 'io.github.cerothen.themis')).toBe(false);
    expect(isOwner('No device owner.', 'io.github.cerothen.themis')).toBe(false);
  });
  it('spots failed commands', () => {
    expect(looksFailed("java.lang.IllegalStateException: Not allowed to set the device owner because there are already some accounts on the device")).toBe(true);
    expect(looksFailed('Success: Device owner set to package ComponentInfo{...}')).toBe(false);
    expect(looksFailed('')).toBe(false);
  });
  it('finds the app under any name', () => {
    const out = `4 receivers found:
  priority=0 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false
  com.google.android.gms/.auth.managed.admin.DeviceAdminReceiver
  priority=0 preferredOrder=0 match=0x108000 specificIndex=-1 isDefault=false
  app.x.uid1/io.github.cerothen.themis.agent.AdminReceiver
  io.github.cerothen.themis/.agent.AdminReceiver`;
    expect(parseCopies(out)).toEqual(['app.x.uid1', 'io.github.cerothen.themis']);
    expect(parseCopies('No receivers found')).toEqual([]);
  });
  it('knows root managers', () => {
    expect(rootManager('package:android\npackage:com.topjohnwu.magisk', '')?.name).toBe('Magisk');
    expect(rootManager('package:android', '/system/bin/su')?.name).toBe('');
    expect(rootManager('package:android', '')).toBeNull();
  });
  it('says why the app has no root', async () => {
    expect(await askForRoot(async () => 'Broadcast completed: result=1', 'a.b')).toBe('');
    expect(await askForRoot(async () => 'Broadcast completed: result=2, data="Permission denied"', 'a.b')).toBe('Permission denied');
  });
  it('removes the old app once it has let go', async () => {
    const ran: string[] = [];
    let owner = true;
    const run = async (c: string) => {
      ran.push(c);
      return c.startsWith('dumpsys') ? (owner ? 'Device Owner:\n admin=ComponentInfo{a.old/x}' : '') : c.startsWith('pm uninstall') ? 'Success' : '';
    };
    expect(await removeCopies(run, ['a.old'], async () => { owner = false; }, 0)).toBe('');
    expect(ran).toContain('pm uninstall a.old');
    owner = true;
    ran.length = 0;
    expect(await removeCopies(run, ['a.old'], async () => undefined, 0, 2)).toBe('a.old');
    expect(await removeCopies(run, ['a.old'])).toBe('a.old');
    expect(ran).not.toContain('pm uninstall a.old');
    await expect(removeCopies(async (c) => (c.startsWith('dumpsys') ? '' : c.startsWith('pm path') ? 'package:/x' : 'Failure [DELETE_FAILED]'), ['a.old'])).rejects.toThrow('DELETE_FAILED');
  });
  const status = 'Wifi is connected to "Our Home"\nWifiInfo: SSID: "Our Home", BSSID: 02:15:b2:00:00:01, MAC: 02:15:b2:00:00:00, Supplicant state: COMPLETED';
  const scan = `    BSSID              Frequency      RSSI           Age(sec)     SSID                                 Flags
  02:15:b2:00:00:01       2437        -50             32.684    Our Home                       [ESS]
  02:15:b2:00:00:02       5180    -62(0:-62/1:-70)     2.684    Our Home                       [WPA2-PSK-CCMP][ESS]
  02:15:b2:00:00:03       2437        -50              2.684    Our Home 2                     [ESS]`;
  it('finds the access points of the Wi-Fi in use', () => {
    expect(accessPoints(status, scan)).toEqual(['02:15:b2:00:00:02', '02:15:b2:00:00:01']);
    expect(accessPoints(status.replaceAll('"', ''), '')).toEqual(['02:15:b2:00:00:01']);
    expect(accessPoints('Wifi is not connected', scan)).toEqual([]);
  });
  it('pairs over the cable and turns wireless debugging off again', async () => {
    const ran: string[] = [];
    const device = (answer: string) => async (c: string) => {
      ran.push(c);
      return c.startsWith('cmd wifi status') ? status : c.startsWith('cmd wifi') ? scan : c.startsWith('am ') ? answer : '';
    };
    expect(await pairOverCable(device('Broadcast completed: result=1'), 'a.b')).toBe('');
    expect(ran.filter((c) => c.startsWith('service call adb 4')).at(-1)).toContain('02:15:b2:00:00:01');
    const code = ran.find((c) => c.startsWith('service call adb 9'))!.split(' ').at(-1)!;
    expect(code).toMatch(/^[0-9a-f]{26}$/);
    expect(ran.find((c) => c.startsWith('am '))).toContain(`--es code ${code}`);
    expect(ran.at(-1)).toBe('settings put global adb_wifi_enabled 0');
    expect(await pairOverCable(device('Broadcast completed: result=2, data="no answer"'), 'a.b')).toBe('no answer');
    expect(await pairOverCable(async () => 'Wifi is disabled', 'a.b')).toBe('no_wifi');
  });
});
