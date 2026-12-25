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
  const aunt = { isAdmin: false, permissions: ['children.view', 'devices.view', 'devices.screen', 'reports.view'], itemPermissions: { A: ['devices.view', 'devices.screen'], B: ['devices.view'] } };
  expect(mayRead(aunt, '/devices/A/live')).toBe(true);
  expect(mayRead(aunt, '/devices/B/live')).toBe(false);
  expect(mayRead(aunt, '/devices/B/status')).toBe(true);
  expect(mayRead(aunt, '/devices/B/locations')).toBe(true);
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

test('an unreachable server gets one try, not a page of them', async () => {
  reply = () => Promise.reject(new TypeError('Failed to fetch'));
  const all = await Promise.allSettled(['/children', '/devices', '/live'].map(get));
  expect(all.map((r) => r.status)).toEqual(['rejected', 'rejected', 'rejected']);
  expect(asked).toEqual(['/children']);
});
