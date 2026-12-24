import { expect, it } from 'vitest';
import type { Ent } from '../rest';
import { homeTiles } from './homePreview';

const group = (id: string, ...apps: string[]): Ent => ({ id, name: id, packages: apps.map((packageName) => ({ packageName })) });
const link = (softwareGroupId: string, action: string) => ({ kind: 'software', softwareGroupId, action });

it('shows the apps of the linked groups by name, the first group deciding', () => {
  const groups = [group('games', 'a.chess', 'a.tag'), group('tools', 'a.sums', 'a.tag'), group('never', 'a.sums', 'a.shop')];
  const names = new Map([['a.chess', 'Queens'], ['a.sums', 'Calculator']]);
  expect(homeTiles([link('games', 'schedule'), link('never', 'deny'), link('tools', 'allow'), { kind: 'schedule', scheduleId: 'games' }], groups, names)).toEqual([
    { id: 'a.tag', label: 'a.tag', always: false }, { id: 'a.chess', label: 'Queens', always: false },
  ]);
  expect(homeTiles([link('tools', 'allow'), link('games', 'limit')], groups, names).map((x) => [x.label, x.always])).toEqual([['a.tag', true], ['Calculator', true], ['Queens', false]]);
});
