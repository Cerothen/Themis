import { describe, expect, it } from 'vitest';
import { fromStore, managerOf, mergeApps, type Installed, type Package, type Required } from './deviceApps';

const app = (id: string, label: string, launchable = true): Installed => ({ package: id, label, launchable, system: false });
const p = (manager: Package['manager'], id: string, name: string, apps?: string[], o: Partial<Package> = {}): Package => ({ manager, id, name, apps, ...o });
const show = (l: ReturnType<typeof mergeApps>) => l.map((a) => `${a.label}: ${a.pkg ? managerOf(a.pkg) || 'manual' : '-'}`);

describe('the apps of a device', () => {
  const installed = [app('firefox.exe', 'Firefox'), app('c:/firefox/*', 'Mozilla Firefox', false), app('paint.exe', 'Paint'), app('c:/runtime/*', 'Runtime', false), app('agent.exe', 'Background', false)];
  it('has each program once, with where it came from', () => {
    const l = mergeApps(installed, [], [
      p('winget', 'Mozilla.Firefox', 'Mozilla Firefox', ['Firefox.exe', 'c:/firefox/*'], { version: '146', available: '147' }),
      p('manual', 'ARP\\paint', 'Paint', ['paint.exe']), p('manual', 'ARP\\rt', 'Runtime', ['c:/runtime/*']), p('manual', 'ARP\\tool', 'Tool'),
      p('unigetui', 'npm/paint', 'Paint'),
    ], false);
    expect(show(l)).toEqual(['Firefox: winget', 'Paint: manual', 'Runtime: manual', 'Tool: manual', 'Paint: npm (UniGetUI)']);
    expect(l[0]).toMatchObject({ version: '146', package: 'firefox.exe' });
    expect(new Set(l.map((a) => a.key)).size).toBe(l.length);
  });
  it('goes by the name with an older app on the computer, but never gives one program two packages', () => {
    const l = mergeApps(installed, [], [p('chocolatey', 'firefox', 'firefox'), p('winget', 'Mozilla.Firefox', 'Firefox')], false);
    expect(show(l)).toEqual(['Firefox: Chocolatey', 'Paint: -', 'Firefox: winget']);
  });
  it('keeps what groups ask for, and all apps when wanted', () => {
    const four = { package: 'four.exe', name: 'Four', state: 'waiting' } as Required;
    expect(show(mergeApps(installed, [four], [], true))).toEqual(['Four: -', 'Firefox: -', 'Mozilla Firefox: -', 'Paint: -', 'Runtime: -', 'Background: -']);
    expect(mergeApps(installed, [four], [], false)[0].missing).toBe(true);
  });
  it('knows an app of the Store by its id', () => {
    expect([fromStore('microsoft.minecraftuwp_8wekyb3d8bbwe'), fromStore('paint.exe'), fromStore('c:/a_8wekyb3d8bbwe/*')]).toEqual([true, false, false]);
  });
});
