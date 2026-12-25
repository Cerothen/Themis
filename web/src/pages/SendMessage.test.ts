import { expect, test } from 'vitest';
import type { Schemas } from '../api/client';
import { inUseBy } from './SendMessage';

const device = (id: string, childId: string, more: object = {}) => ({ id, name: `Device ${id}`, connection: 'online', state: 'awake', now: { childId, state: 'open', reportedAt: '' }, ...more }) as Schemas['DeviceLive'];

test('a message to children goes to the devices they are using', () => {
  const children = [{ id: 'a', name: 'Alex' }, { id: 's', name: 'Sam' }, { id: 'r', name: 'Robin' }, { id: 'k', name: 'Kim' }];
  const devices = [device('1', 'a'), device('2', 'a', { connection: 'asleep' }), device('3', 's', { connection: 'asleep' }), device('4', 'r'), device('5', 'other'), device('6', 'k', { now: { childId: 'k', state: 'open', reportedAt: '', away: true } })];
  expect(inUseBy(children, devices, (id) => id !== '4')).toEqual({ targets: [{ id: '1', name: 'Alex (Device 1)' }], missed: ['Sam', 'Robin', 'Kim'] });
});
