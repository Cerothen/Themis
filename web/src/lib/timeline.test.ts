import { describe, expect, it } from 'vitest';
import { aroundActivity, countedTimes, daysView, screenTimes, sessions, ticks, windowColors, type Span } from './timeline';

const iso = (n: number) => new Date(n).toISOString();
const at = (s: string) => Date.parse(`2026-12-26T${s}Z`);
const span = (pkg: string, start: string, end: string, counted = true): Span => ({ childId: 'kid', deviceId: 'tab', package: pkg, start: at(start), end: at(end), counted });

describe('timeline', () => {
  it('has the days of the time zone, also when the clocks change', () => {
    expect(daysView('2026-12-26', '2026-12-26', 'America/Toronto').map(iso)).toEqual(['2026-12-26T05:00:00.000Z', '2026-12-27T05:00:00.000Z']);
    expect(daysView('2026-03-08', '2026-03-08', 'America/Toronto').map(iso)).toEqual(['2026-03-08T05:00:00.000Z', '2026-03-09T04:00:00.000Z']);
  });
  it('puts marks at round times on the clock', () => {
    const day = ticks(daysView('2026-12-26', '2026-12-26', 'America/Toronto'), 8, 'America/Toronto');
    expect(day.at.map((t) => iso(t).slice(11, 16))).toEqual(['05:00', '08:00', '11:00', '14:00', '17:00', '20:00', '23:00', '02:00', '05:00']);
    expect(ticks([at('10:00:20'), at('10:02:10')], 5, 'Asia/Kolkata')).toEqual({ step: 30_000, at: ['10:00:30', '10:01:00', '10:01:30', '10:02:00'].map(at) });
    expect(ticks(daysView('2026-03-08', '2026-03-08', 'America/Toronto'), 8, 'America/Toronto').at.map((t) => iso(t).slice(11, 16)).slice(0, 3)).toEqual(['05:00', '07:00', '10:00']);
  });
  it('joins what belongs together', () => {
    const list = [span('game', '10:00:00', '10:05:00'), span('game', '10:05:00', '10:06:00', false), span('home', '10:06:01', '10:06:05', false), span('game', '10:06:05', '10:07:00'), span('read', '10:07:00', '10:08:00')];
    expect(sessions(list).map((s) => [s.package, iso(s.start).slice(11, 19), iso(s.end).slice(11, 19), s.countedMs / 1000])).toEqual([
      ['game', '10:00:00', '10:06:00', 300], ['home', '10:06:01', '10:06:05', 0], ['game', '10:06:05', '10:07:00', 55], ['read', '10:07:00', '10:08:00', 60],
    ]);
    expect(countedTimes(list).map((v) => v.map((t) => iso(t).slice(11, 19)))).toEqual([['10:00:00', '10:05:00'], ['10:06:05', '10:08:00']]);
    expect(screenTimes(list).map((v) => v.map((t) => iso(t).slice(11, 19)))).toEqual([['10:00:00', '10:08:00']]);
  });
  it('opens half an hour around what happened, within the days', () => {
    const range = daysView('2026-12-26', '2026-12-26', 'UTC');
    expect(aroundActivity([span('a', '10:00:00', '10:05:00'), span('b', '23:50:00', '23:55:00')], range).map(iso)).toEqual(['2026-12-26T09:30:00.000Z', '2026-12-27T00:00:00.000Z']);
    expect(aroundActivity([], range)).toEqual(range);
  });
  it('gives each window one colour for all its parts and days', () => {
    const w = (ref: string, start: number, mode: 'no_access' | 'time_limited' = 'time_limited') => ({ ref, mode, start });
    const day = w('week/0/2026-12-26', 1), homework = w('week/1/2026-12-26', 2), night = w('outside/2026-12-26', 0, 'no_access');
    const color = windowColors([homework, w('week/0/2026-12-26', 3), day, night, w('temp/x', 4)]);
    expect(color(w('week/0/2026-12-27', 9))).toBe(color(day));
    expect(new Set([day, homework, night, w('temp/x', 4)].map(color)).size).toBe(4);
  });
});
