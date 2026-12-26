import { describe, expect, it } from 'vitest';
import en from '../locales/en.json';
import { appRule, each, needed, pathRule, rules, serviceRule, type RuleName } from './validate';

const key = 'yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk=';
const tunnel = `[Interface]\nPrivateKey = ${key}\nAddress = 10.0.0.2/32, fd00::2/128\nDNS = 10.0.0.1\n\n[Peer] # home\nPublicKey = ${key}\nAllowedIPs = 0.0.0.0/0, ::/0\nEndpoint = vpn.example.com:51820\n`;
const cases: Partial<Record<RuleName, [good: string[], bad: string[]]>> = {
  email: [['', 'a@example.com', 'a+b@home.lan'], ['a', 'a@', 'a b@example.com']],
  sender: [['Home <home@example.com>', 'home@example.com'], ['Home']],
  url: [['http://192.168.1.4:8080/x', 'https://ntfy.sh/topic', 'http://nas:3000'], ['ntfy.sh', 'ftp://x.example', 'https://']],
  https: [['https://example.com/list.txt'], ['http://example.com', 'example.com']],
  host: [['smtp.example.com', '10.0.0.2', 'nas', 'fd00::1'], ['https://x.example', 'a b', 'x:25']],
  hostPort: [['nas:514', '10.0.0.2:514', '[fd00::1]:514', '/dev/log'], ['nas:99999']],
  port: [['25', '587'], ['0', '70000', 'x']],
  domain: [['example.com', 'sub.example.co.uk', 'zip', 'münchen.de', '_dmarc.example.com'], ['https://example.com', '*.example.com', 'example.com/path', '1.2.3.4', 'a b.com']],
  address: [['10.0.0.5', '10.0.0.0/24', 'fd00::/8'], ['10.0.0', 'proxy']],
  phone: [['911', '+1 (416) 555-0123', '*98', '416.555.0123'], ['mom', '1', '555x']],
  androidApp: [['com.example.game', 'android', 'com.Foo_bar.x1'], ['minecraft', 'com.example.', 'com example']],
  bundleId: [['com.example.game', 'com.my-app.x'], ['Minecraft']],
  windowsApp: [['minecraft.exe', 'Microsoft.MinecraftUWP_8wekyb3d8bbwe', 'C:\\Games\\*', 'publisher:Mojang AB'], ['C:\\*\\x.exe', 'a|b', '*']],
  mac: [['00:11:22:AA:bb:cc', '00-11-22-aa-bb-cc'], ['00:11:22', '0011.22aa.bbcc', '00:11:22:aa:bb:gg']],
  ssid: [['Home', 'Zuhause ü'], ['ü'.repeat(17)]],
  wpaPassword: [['12345678', 'a'.repeat(63), 'ab'.repeat(32)], ['1234567', 'x'.repeat(64)]],
  color: [['', '#1a2B3c'], ['#fff', 'red']],
  date: [['2026-02-28'], ['2026-02-30']],
  time: [['08:00', '24:00'], ['25:00']],
  headers: [['Authorization: Bearer x\nX-Tag: y', 'A:'], ['no colon here', 'bad name: x']],
  headerName: [['Remote-User'], ['Remote User', 'x:']],
  region: [['eu-central-1', 'us-gov-west-1'], ['europe']],
  arn: [['arn:aws:sns:us-east-1:123456789012:home'], ['home']],
  version: [['d26.12.230326', '1.0'], ['1 0', '-x']],
  windowsUser: [['Alex', 'Alex B'], ['a/b', 'x'.repeat(21), '..']],
  folder: [['Photos 2026'], ['a/b', '..']],
  wireguard: [[tunnel], ['hello', tunnel.replace('[Peer]', '[Pear]'), tunnel.replace(key, 'short'), tunnel.replace(':51820', '')]],
};

describe('rules for typed text', () => {
  for (const [name, [good, bad]] of Object.entries(cases)) {
    it(name, () => {
      const r = rules[name as RuleName];
      expect(good.filter((v) => r(v))).toEqual([]);
      expect(bad.filter((v) => !r(v))).toEqual([]);
    });
  }
  it('checks lists, needed fields and services', () => {
    expect(each(rules.phone)('911, +14165550123')).toBe('');
    expect(each(rules.phone)('911, mom')).toBe('phone');
    expect(needed()('  ')).toBe('required');
    expect(serviceRule('smtp', 'to')('a@example.com, b@example.com')).toBe('');
    expect(serviceRule('smtp', 'port')('')).toBe('required');
    expect(serviceRule('slack', 'token')('')).toBe('');
    expect(appRule('ios')('Minecraft')).toBe('bundle');
    expect(pathRule('windows')('Users')).toBe('path_windows');
    expect(pathRule('android')('Download')).toBe('path');
  });
  it('has a text for every code', () => {
    const codes = Object.entries(cases).flatMap(([n, [, bad]]) => bad.map((v) => rules[n as RuleName](v)));
    expect([...codes, 'number', 'word', 'method', 'network', 'username', 'path', 'path_windows'].filter((c) => !(c in en.err))).toEqual([]);
  });
});
