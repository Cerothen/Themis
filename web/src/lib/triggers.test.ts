import { describe, expect, it } from 'vitest';
import { fits, isWifi, leaves, met, move, sentence, step, triggerProblems, type Trigger } from './triggers';

const a: Trigger = { kind: 'bluetooth_connected', name: 'a' };
const b: Trigger = { kind: 'bluetooth_seen', name: 'b' };
const c: Trigger = { kind: 'charging' };
const d: Trigger = { kind: 'no_internet' };
const all = (...items: Trigger[]): Trigger => ({ op: 'all', items });
const any = (...items: Trigger[]): Trigger => ({ op: 'any', items });
const short = (t: Trigger) => sentence(t, (x) => x.name ?? x.kind!.slice(0, 2), { all: '&', any: '|' });

describe('triggers', () => {
  it('asks for the name of a Wi-Fi in range as for one it is on', () => {
    expect(isWifi('wifi_seen')).toBe(true);
    expect(triggerProblems(any({ kind: 'wifi_seen', address: '00:11:22:aa:bb:cc' }))).toEqual([{ path: 'triggers.items[0].name', code: 'required' }]);
  });
  it('reads as a sentence', () => {
    expect(short(any(a, all(b, any(c, d))))).toBe('a | (b & (ch | no))');
    expect(short(any(all(b, c)))).toBe('b & ch');
    expect(short(any(all(a, b), all(c, d)))).toBe('(a & b) | (ch & no)');
    expect(short(any(any(all(a)), all()))).toBe('a');
  });
  it('moves within a list, into a block and out of it', () => {
    const t = any(a, all(b, c), d);
    expect(short(move(t, [0], [3]))).toBe('(b & ch) | no | a');
    expect(short(move(t, [2], [0]))).toBe('no | a | (b & ch)');
    expect(short(move(t, [0], [1, 1]))).toBe('(b & a & ch) | no');
    expect(short(move(t, [2], [1, 0]))).toBe('a | (no & b & ch)');
    expect(short(move(t, [1, 0], [2]))).toBe('a | ch | b | no');
    expect(move(t, [1], [1, 1])).toBe(t);
  });
  it('steps through every place with the arrows', () => {
    let t = any(a, all(b, c), d);
    const seen = [];
    for (let p: number[] | undefined = [0]; (p = step(t, p, 1)); ) {
      t = move(t, find(t), p);
      seen.push(short(t));
      p = find(t);
    }
    expect(seen).toEqual(['(a & b & ch) | no', '(b & a & ch) | no', '(b & ch & a) | no', '(b & ch) | a | no', '(b & ch) | no | a']);
    expect(short(move(t, find(t), step(t, find(t), -1)!))).toBe('(b & ch) | a | no');
  });
  it('does not nest too deep', () => {
    const t = any(all(any(all(any(a)))), all(b));
    expect(fits(t, [1], [0, 0, 0, 0, 0])).toBe(false);
    expect(fits(t, [1, 0], [0, 0, 0, 0, 0])).toBe(true);
  });
  it('knows when one alone is enough', () => {
    const only = (t: Trigger) => met(t, (x) => x.kind === 'no_internet');
    expect(only(any(a, d))).toBe(true);
    expect(only(any(a, all(b, d)))).toBe(false);
    expect(only(any(all()))).toBe(false);
    expect(leaves(any(a, all(b, d)))).toEqual([a, b, d]);
  });
  it('names what is wrong as the server does', () => {
    expect(triggerProblems(undefined)).toEqual([]);
    expect(triggerProblems(any())).toEqual([{ path: 'triggers', code: 'trigger_empty' }]);
    expect(triggerProblems(any(a, all({ kind: 'wifi', address: 'x' }, { kind: 'bluetooth_seen', address: '00-11-22-aa-bb-cc' })))).toEqual([
      { path: 'triggers.items[1].items[0].name', code: 'required' }, { path: 'triggers.items[1].items[0].address', code: 'mac' }]);
  });
});

function find(t: Trigger, p: number[] = []): number[] {
  for (const [i, x] of (t.items ?? []).entries()) {
    if (x.name === 'a') return [...p, i];
    const r = find(x, [...p, i]);
    if (r.length) return r;
  }
  return [];
}
