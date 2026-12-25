import { expect, test } from 'vitest';
import { touches } from './live';

test('an event renews only what it can have changed', () => {
  const now = { type: 'device.now' }, child = { type: 'entity.changed', data: { kind: 'child' } };
  for (const key of ['live', '/devices', 'device-status', 'requests', 'child-time']) expect(touches(now, key)).toBe(true);
  for (const key of ['me', 'branding', '/games', '/policies', '/children', 'registry']) expect(touches(now, key)).toBe(false);
  expect(touches(child, '/children')).toBe(true);
  expect(touches(child, '/policies')).toBe(true); // "used by"
  expect(touches(child, 'me')).toBe(true); // what one may do with it
  expect(touches({ type: 'entity.changed', data: { kind: 'policy' } }, 'me')).toBe(false);
  expect(touches({ type: 'entity.changed', data: { kind: 'group' } }, 'me')).toBe(true);
  expect(touches({ type: 'entity.changed', data: { kind: 'settings' } }, 'branding')).toBe(true);
});
