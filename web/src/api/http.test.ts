import { beforeEach, expect, test, vi } from 'vitest';
import { http, mayRead, setPerson, whenSignedOut } from './http';

const get = (path: string) => http(new Request(`http://themis.test/api/v1${path}`));
const asked: string[] = [];
let reply: (path: string) => Promise<Response> | Response;
const parent = { isAdmin: false, permissions: ['children.view', 'devices.view'] };

beforeEach(async () => {
  asked.length = 0;
  reply = () => new Response('[]');
  vi.stubGlobal('fetch', (r: Request) => {
    const path = new URL(r.url).pathname.replace('/api/v1', '');
    asked.push(path);
    return Promise.resolve(reply(path));
  });
  window.dispatchEvent(new Event('online')); // as after a pause
  setPerson(null);
  setPerson(parent);
});

test('knows what a person may read', () => {
  expect(mayRead(parent, '/children/01X/time')).toBe(true);
  expect(mayRead(parent, '/games')).toBe(false);
  expect(mayRead(parent, '/custom-games/sessions')).toBe(false);
  expect(mayRead(parent, '/devices/01X/live')).toBe(false);
  expect(mayRead(parent, '/settings/sign-in')).toBe(false);
  expect(mayRead(parent, '/me')).toBe(true);
  expect(mayRead({ isAdmin: true }, '/settings/sign-in')).toBe(true);
});

test('goes by the permissions for the one child or device', () => {
  const aunt = { isAdmin: false, permissions: ['children.view', 'devices.view', 'devices.screen', 'reports.view'], itemPermissions: { A: ['devices.view', 'devices.screen'], B: ['devices.view'], C: ['devices.view', 'reports.view'] } };
  expect(mayRead(aunt, '/devices/A/live')).toBe(true);
  expect(mayRead(aunt, '/devices/B/live')).toBe(false);
  expect(mayRead(aunt, '/devices/B/status')).toBe(true);
  expect(mayRead(aunt, '/devices/B/locations')).toBe(false);
  expect(mayRead(aunt, '/devices/C/locations')).toBe(true); // a child who uses it has it
  expect(mayRead(aunt, '/devices/JustAdded/live')).toBe(true);
  expect(mayRead(aunt, '/devices')).toBe(true);
});

test('what is not allowed never reaches the server', async () => {
  expect((await get('/games')).status).toBe(403);
  expect(asked).toEqual([]);
});

test('a refusal nobody foresaw is not repeated until the permissions change', async () => {
  reply = () => new Response('{}', { status: 403 });
  await get('/something-new');
  expect((await get('/something-new')).status).toBe(403);
  expect(asked).toHaveLength(1);
  setPerson({ ...parent, permissions: ['children.view'] });
  await get('/something-new');
  expect(asked).toHaveLength(2);
});

test('once signed out, only the sign-in is asked', async () => {
  const told = vi.fn();
  whenSignedOut(told);
  reply = (p) => new Response('{}', { status: p === '/branding' ? 200 : 401 });
  const all = await Promise.all(['/children', '/devices', '/live', '/chores'].map(get));
  expect(all.map((r) => r.status)).toEqual([401, 401, 401, 401]);
  expect(asked).toEqual(['/children']);
  expect(told).toHaveBeenCalledTimes(1);
  await get('/me');
  await get('/branding');
  expect(asked).toEqual(['/children', '/me', '/branding']);
});

test('after a pause the first read goes alone, then the rest together', async () => {
  let answer!: (r: Response) => void;
  reply = (p) => (p === '/children' ? new Promise((r) => { answer = r; }) : new Response('[]'));
  const all = Promise.all(['/children', '/devices', '/live'].map(get));
  await new Promise((r) => setTimeout(r, 20));
  expect(asked).toEqual(['/children']);
  answer(new Response('[]'));
  await all;
  expect(asked).toEqual(['/children', '/devices', '/live']);
});

test('told "too early", everything pauses and then one request goes alone', async () => {
  vi.useFakeTimers();
  try {
    await get('/me'); // the connection stands
    asked.length = 0;
    let early = true;
    reply = () => new Response(early ? '' : '[]', { status: early ? 425 : 200 });
    const all = Promise.all([...['/children', '/devices', '/live'].map(get), http(new Request('http://themis.test/api/v1/chores', { method: 'POST', body: '{"a":1}' }))]);
    await vi.advanceTimersByTimeAsync(900);
    expect(asked).toHaveLength(4);
    const later = get('/children/01X/time'); // new ones wait too
    await vi.advanceTimersByTimeAsync(300);
    expect(asked).toHaveLength(5); // one try, refused again: now two seconds
    await vi.advanceTimersByTimeAsync(1_500);
    expect(asked).toHaveLength(5);
    early = false;
    await vi.advanceTimersByTimeAsync(1_500);
    expect((await all).map((r) => r.status)).toEqual([200, 200, 200, 200]);
    await vi.advanceTimersByTimeAsync(500);
    expect((await later).status).toBe(200);
    expect(asked).toHaveLength(10);
  } finally {
    vi.useRealTimers();
  }
});

test('a proxy that never stops saying "too early" is asked a few times only', async () => {
  vi.useFakeTimers();
  try {
    reply = () => new Response('', { status: 425 });
    const r = get('/children');
    await vi.advanceTimersByTimeAsync(120_000);
    expect((await r).status).toBe(425);
    expect(asked).toHaveLength(4);
    reply = () => new Response('[]');
    const ok = get('/children'); // ends the pause for the tests that follow
    await vi.advanceTimersByTimeAsync(40_000);
    expect((await ok).status).toBe(200);
  } finally {
    vi.useRealTimers();
  }
});

test('wrong passwords too often is told at once', async () => {
  reply = () => new Response('{}', { status: 429 });
  const r = await http(new Request('http://themis.test/api/v1/auth/login', { method: 'POST', body: '{}' }));
  expect(r.status).toBe(429);
  expect(asked).toEqual(['/auth/login']);
});

test('an unreachable server gets one try, not a page of them', async () => {
  reply = () => Promise.reject(new TypeError('Failed to fetch'));
  const all = await Promise.allSettled(['/children', '/devices', '/live'].map(get));
  expect(all.map((r) => r.status)).toEqual(['rejected', 'rejected', 'rejected']);
  expect(asked).toEqual(['/children']);
});
