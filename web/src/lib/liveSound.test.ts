import { expect, test } from 'vitest';
import { begins, readSound } from './liveSound';

const bytes = (...b: number[]) => new Uint8Array(b).buffer;

test('sound is told from pictures and read lowest byte first', () => {
  const s = readSound(bytes(0x53, 0x4e, 0x44, 0x31, 0xc0, 0x5d, 0, 0, 0, 0x40, 0, 0x80))!;
  expect(s.rate).toBe(24000);
  expect([...s.samples]).toEqual([0.5, -1]);
  expect(readSound(bytes(0x53, 0x4e, 0x44, 0x31, 0xc0, 0x5d, 0, 0))!.samples).toHaveLength(0);
  expect(readSound(bytes(0xff, 0xd8, 0xff, 0xe0, 0, 0, 0, 0, 0, 0))).toBeNull();
  expect(readSound(bytes(0x53, 0x4e))).toBeNull();
});

test('pieces follow each other, start later after a gap and never lag far behind', () => {
  expect(begins(10, 10.3)).toBe(10.3);
  expect(begins(10, 9)).toBeCloseTo(10.2);
  expect(begins(10, 11)).toBeNull();
});
