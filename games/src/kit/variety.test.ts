import { describe, expect, it } from 'vitest';
import variety from '../../../shared/games/variety.json';
import sentences from '../games/sentences/sentences.json';
import { Rng } from './rng';
import { misspellings } from './spelling';
import words from './words.json';

const at = (seed: number) => new Rng(Math.random, String(seed));
const runs = (from: number, count: number, draw: (r: Rng) => unknown) => Array.from({ length: count }, (_, i) => draw(at(from + i)));

describe('deal', () => {
  const list = [...'ABCDEFGHIJKLMNOPQRSTUVWXYZ'];
  it('goes through the whole list, and then brings nothing back soon', () => {
    const dealt = runs(26 * 1000, 26 * 20, (r) => r.deal(list));
    expect(new Set(dealt.slice(0, 26)).size).toBe(26);
    expect(new Set(dealt.slice(26, 52)).size).toBe(26);
    expect(dealt.slice(0, 26)).not.toEqual(dealt.slice(26, 52));
    dealt.forEach((v, i) => { const next = dealt.indexOf(v, i + 1); if (next > 0) expect(next - i).toBeGreaterThanOrEqual(16); });
  });
  it('gives the same for the same seed', () => expect(runs(5, 50, (r) => r.deal(list))).toEqual(runs(5, 50, (r) => r.deal(list))));
  it('keeps a deck for each kind, however often it comes', () => {
    const kinds = ['a', 'a', 'b'], dealt = runs(3 * 26 * 26 * 100, 3 * 26, (r) => { const kind = r.deal(kinds); return [kind, r.deal(list)].join(); });
    const of = (k: string) => dealt.filter((v) => String(v)[0] === k);
    expect(of('a')).toHaveLength(52);
    expect(new Set(of('a').slice(0, 26)).size).toBe(26);
    expect(new Set(of('b')).size).toBe(26);
  });
  it('takes any seed a host may give', () => {
    for (const seed of ['0', '18446744073709551615', '9007199254740993', '']) expect(list).toContain(new Rng(Math.random, seed).deal(list));
  });
});

it('has many words and sentences for every grade, each once', () => {
  const all = Object.values(words.grades).flat();
  expect(new Set(all.map((w) => w.toLowerCase())).size).toBe(all.length);
  for (const list of Object.values(words.grades)) expect(list.length).toBeGreaterThanOrEqual(140);
  for (const { sentences: list } of Object.values(sentences.grades)) {
    expect(list.length).toBeGreaterThanOrEqual(50);
    expect(new Set(list).size).toBe(list.length);
    // At least two different choices, the right one first.
    for (const s of list) { const holes = (s.match(/\[[^\]]+\]/g) ?? []).map((c) => c.slice(1, -1)); expect(holes.length, s).toBeGreaterThan(0); for (const c of holes) expect(new Set(c.split('|')).size, s).toBe(Math.max(2, c.split('|').length)); }
  }
});

it('offers no wrong spelling that is a word said the same', () => {
  for (const word of ['bee', 'in', 'bread', 'add']) for (let i = 0; i < 50; i++) for (const w of misspellings(word, 3, new Rng(Math.random))) expect(['be', 'inn', 'bred', 'ad']).not.toContain(w);
});

it('has at least 40 different questions for every game and grade (npm run count)', () => {
  for (const [game, grades] of Object.entries(variety)) for (const [grade, n] of Object.entries(grades)) expect(n, `${game} ${grade}`).toBeGreaterThanOrEqual(40);
});
