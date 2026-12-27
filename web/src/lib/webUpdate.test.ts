import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { IDLE_MS, webUpdater } from './webUpdate';

const reload = vi.fn();
const offer = vi.fn<(now: () => void) => void>();
let busy = false;
const start = () => webUpdater({ busy: () => busy, offer, reload });

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  busy = false;
  sessionStorage.clear();
  document.head.innerHTML = '<meta name="web-build" content="old">';
  document.body.innerHTML = '<button>b</button><input>';
});
afterEach(() => { vi.useRealTimers(); });

const press = (what: string) => document.querySelector(what)!.dispatchEvent(new Event('pointerdown', { bubbles: true }));

test('the same version, or none, changes nothing', async () => {
  const u = start();
  await u.seen('old');
  await u.seen(null);
  vi.advanceTimersByTime(60_000);
  expect(reload).not.toHaveBeenCalled();
});

test('a page nobody touched loads again at once, and only once', async () => {
  await start().seen('new');
  expect(reload).toHaveBeenCalledTimes(1);
  // Still the old one, from a cache on the way.
  reload.mockClear();
  await start().seen('new');
  vi.advanceTimersByTime(60_000);
  expect(reload).not.toHaveBeenCalled();
  expect(offer).not.toHaveBeenCalled();
  await start().seen('newer');
  expect(reload).toHaveBeenCalled();
});

test('a page in use offers it and waits for a quiet moment', async () => {
  const u = start();
  press('button');
  await u.seen('new');
  expect(reload).not.toHaveBeenCalled();
  expect(offer).toHaveBeenCalledTimes(1);
  vi.advanceTimersByTime(IDLE_MS + 3_000);
  expect(reload).toHaveBeenCalled();
});

test('a live screen is updated when it was just opened, not once somebody uses it', async () => {
  history.replaceState(null, '', '/screen/1');
  try {
    await start().seen('new');
    expect(reload).toHaveBeenCalledTimes(1);
    const u = start();
    press('button');
    await u.seen('newer');
    vi.advanceTimersByTime(10 * 60_000);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(offer).toHaveBeenCalledTimes(1);
  } finally {
    history.replaceState(null, '', '/');
  }
});

test('what was typed is kept until another page is opened', async () => {
  const u = start();
  press('input');
  await u.seen('new');
  vi.advanceTimersByTime(10 * 60_000);
  expect(reload).not.toHaveBeenCalled();
  u.moved();
  expect(reload).toHaveBeenCalled();
});

test('an open window and an upload are waited for; the button does it now', async () => {
  document.body.innerHTML += '<div role="dialog"></div>';
  busy = true;
  await start().seen('new');
  document.querySelector('[role=dialog]')!.remove();
  vi.advanceTimersByTime(30_000);
  expect(reload).not.toHaveBeenCalled();
  offer.mock.calls[0]![0]();
  expect(reload).toHaveBeenCalledTimes(1);
});

test('a field that is saved at once keeps nothing back', async () => {
  document.body.innerHTML += '<div data-saved><input id="saved"></div>';
  const u = start();
  press('#saved');
  await u.seen('new');
  vi.advanceTimersByTime(10 * 60_000);
  expect(reload).toHaveBeenCalled();
});
