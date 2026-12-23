import { expect, test } from 'vitest';
import { fromKey, inputQueue, type LiveInput } from './remoteKeys';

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

test('input goes out in order, letters together, and stops after a failure', async () => {
  const sent: LiveInput[] = [];
  const go: (() => void)[] = [];
  const errors: unknown[] = [];
  let fail = false;
  const put = inputQueue((v) => new Promise((ok, no) => { sent.push(v); go.push(() => (fail ? no(new Error('x')) : ok(null))); }), (e) => errors.push(e));
  const next = async () => { go.shift()!(); await new Promise((r) => setTimeout(r)); };
  for (const c of 'abc') put({ kind: 'text', text: c });
  put({ kind: 'key', key: 'enter' });
  expect(sent).toEqual([{ kind: 'text', text: 'a' }]);
  await next();
  expect(sent.at(-1)).toEqual({ kind: 'text', text: 'bc' });
  fail = true;
  await next();
  expect(sent).toHaveLength(2);
  expect(errors).toHaveLength(1);
  put({ kind: 'home' });
  expect(sent.at(-1)).toEqual({ kind: 'home' });
});
