import { describe, expect, it } from 'vitest';
import { accessPoints, fill, isOwner, looksFailed, pairOverCable, parseAccounts, parseUsers, setupCommands } from './adbSetup';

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
