import { expect, it } from 'vitest';
import { rank } from './searchRank';

it('puts names before places and explanations, whatever the accents', () => {
  expect(rank('time', 'Time zone')).toBe(0);
  expect(rank('zone', 'Time zone')).toBe(1);
  expect(rank('one', 'Time zone')).toBe(2);
  expect(rank('server lock', 'Edit lock', 'Settings › Server')).toBe(3);
  expect(rank('minutes', 'Edit lock', 'Settings', 'How many minutes')).toBe(3);
  expect(rank('ecran', 'Écran')).toBe(0);
  expect(rank('printer', 'Edit lock', 'Settings')).toBe(-1);
});
