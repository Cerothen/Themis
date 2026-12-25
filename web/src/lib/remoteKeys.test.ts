import { expect, test } from 'vitest';
import { fromKey, inputTo, type LiveInput } from './remoteKeys';

const press = (key: string, o: Partial<KeyboardEvent> & { altGr?: boolean } = {}) =>
  fromKey({ key, code: '', ctrlKey: false, altKey: false, shiftKey: false, metaKey: false, getModifierState: (k) => k === 'AltGraph' && !!o.altGr, ...o });

test('keys and combinations; text is left to the browser', () => {
  for (const k of ['a', ' ', '😀']) expect(press(k)).toBeNull();
  expect(press('É', { shiftKey: true })).toBeNull();
  expect(press('@', { ctrlKey: true, altKey: true, altGr: true })).toBeNull();
  expect(press('Enter')).toEqual({ kind: 'key', key: 'enter' });
  expect(press('Tab', { shiftKey: true })).toEqual({ kind: 'key', key: 'tab', mods: ['shift'] });
  expect(press('C', { ctrlKey: true, shiftKey: true })).toEqual({ kind: 'key', key: 'c', mods: ['ctrl', 'shift'] });
  expect(press('F5')).toEqual({ kind: 'key', key: 'f5' });
  expect(press('å', { altKey: true, code: 'KeyA' })).toEqual({ kind: 'key', key: 'a', mods: ['alt'] });
  for (const k of ['Shift', 'Control', 'Dead', 'AudioVolumeUp', 'F13']) expect(press(k)).toBeNull();
  expect(press('v', { ctrlKey: true })).toBeNull();
  expect(press('v', { metaKey: true })).toBeNull();
});

test('input goes out in order, letters together', async () => {
  const sent: LiveInput[] = [];
  const errors: unknown[] = [];
  let readyState: number = WebSocket.OPEN;
  const put = inputTo(() => ({ readyState, send: (m) => sent.push(JSON.parse(m as string).data) }), (e) => errors.push(e));
  for (const c of 'abc') put({ kind: 'text', text: c });
  expect(sent).toEqual([]);
  put({ kind: 'key', key: 'enter' });
  put({ kind: 'text', text: 'd' });
  await expect.poll(() => sent).toEqual([{ kind: 'text', text: 'abc' }, { kind: 'key', key: 'enter' }, { kind: 'text', text: 'd' }]);
  put({ kind: 'text', text: 'x'.repeat(3000) });
  put({ kind: 'text', text: 'y'.repeat(3000) });
  await expect.poll(() => sent.slice(3).map((v) => v.text!.length)).toEqual([3000, 3000]);
  readyState = WebSocket.CLOSED;
  put({ kind: 'home' });
  expect(errors).toHaveLength(1);
});
