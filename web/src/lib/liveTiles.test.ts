import { expect, test } from 'vitest';
import { place, readTiles } from './liveTiles';

test('reads the parts of a message', () => {
  const b = new Uint8Array([0x54, 0x49, 0x4c, 0x31, 0, 0, 0, 0, 0, 0, 0, 0, 0, 5, 0x16, 3, 0, 0, 2, 0, 0, 0, 7, 8, 2, 0, 1, 0, 0, 1, 1, 0, 0, 0, 9]);
  expect(readTiles(b.buffer)).toEqual({ w: 1280, h: 790, parts: [{ tiles: [], jpeg: new Uint8Array([7, 8]) }, { tiles: [1, 256], jpeg: new Uint8Array([9]) }] });
  expect(readTiles(b.slice(0, 16).buffer)?.parts).toEqual([]);
  expect(() => readTiles(b.slice(0, -1).buffer)).toThrow();
  expect(readTiles(new Uint8Array([0xff, 0xd8, 0xff]).buffer)).toBeNull();
});

test('a tile comes from the middle of its place, and from the edge at the edge', () => {
  expect(place(0, 0, 1280, 790)).toEqual({ x: 0, y: 0, w: 60, h: 60, fromX: 0, fromY: 0 });
  expect(place(23, 17, 1280, 790)).toEqual({ x: 60, y: 60, w: 60, h: 60, fromX: 66, fromY: 66 });
  // The last column begins at 1260, and its place shows 1216 to 1280.
  expect(place(307, 1, 1280, 790)).toEqual({ x: 1260, y: 780, w: 20, h: 10, fromX: 64 + 44, fromY: 54 });
});
