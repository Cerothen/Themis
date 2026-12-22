import { afterEach, describe, expect, it, vi } from 'vitest';
import { targetError } from '../pages/Notifications';
import { copyText } from './clipboard';
import { LEVELS, append, empty, filterLog } from './deviceLog';
import { saveText } from './download';
import { browserName, currentEndpoint, keyBytes, unsubscribe } from './push';

const at = '2026-12-21T10:00:00.000Z';

describe('device log', () => {
  const page = (lines: string[], epoch = 1, next = lines.length) => ({ epoch, next, lines });

  it('gives the lines of a stack trace the level of their entry', () => {
    const s = append(empty, page([`${at} E Server: failed`, 'java.io.IOException', '\tat x.y', `${at} D Server: next`]));
    expect(s.lines.map((l) => l.level).join('')).toBe('EEED');
    expect(append(s, page(['\tat late'], 1, 5)).lines.at(-1)?.level).toBe('D');
  });

  it('starts over with a new epoch and keeps the state when nothing came', () => {
    const s = append(empty, page([`${at} I a: 1`]));
    expect(append(s, page([]))).toBe(s);
    expect(append(s, page([`${at} I a: again`], 2)).lines).toHaveLength(1);
  });

  it('holds a limited number of lines, the newest', () => {
    const s = append(empty, page(Array.from({ length: 50_010 }, (_, i) => `${at} D a: ${i}`)));
    expect(s.lines).toHaveLength(50_000);
    expect(s.lines.at(-1)?.text).toContain('50009');
  });

  it('filters by level and text', () => {
    const { lines } = append(empty, page(LEVELS.map((l) => `${at} ${l} Tag: Text ${l}`)));
    expect(filterLog(lines, 'D', ' ')).toBe(lines);
    expect(filterLog(lines, 'W', '')).toHaveLength(2);
    expect(filterLog(lines, 'D', 'TEXT i')).toHaveLength(1);
  });
});

describe('browser push', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('reads the server key', () => expect([...keyBytes('-_8')]).toEqual([251, 255]));

  it.each([
    ['Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0 Safari/537.36', 'Chrome, Windows'],
    ['Mozilla/5.0 (Windows NT 10.0) AppleWebKit/537.36 Chrome/140.0 Safari/537.36 Edg/140.0', 'Edge, Windows'],
    ['Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 Version/18.0 Safari/605.1.15', 'Safari, macOS'],
    ['Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile Safari/604.1', 'Safari, iOS'],
    ['Mozilla/5.0 (Linux; Android 14; SM-X200) AppleWebKit/537.36 SamsungBrowser/26.0 Chrome/122.0 Safari/537.36', 'Samsung Internet, Android'],
    ['Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0', 'Firefox, Linux'],
    ['something', 'Browser'],
  ])('names %s', (ua, name) => expect(browserName(ua)).toBe(name));

  it('ends only the subscription that the removed target used', async () => {
    const sub = { endpoint: 'https://push/1', unsubscribe: vi.fn() };
    vi.stubGlobal('PushManager', class {});
    vi.stubGlobal('navigator', { serviceWorker: { getRegistration: async () => ({ pushManager: { getSubscription: async () => sub } }) } });
    expect(await currentEndpoint()).toBe('https://push/1');
    await unsubscribe('https://push/2');
    expect(sub.unsubscribe).not.toHaveBeenCalled();
    await unsubscribe('https://push/1');
    expect(sub.unsubscribe).toHaveBeenCalledOnce();
  });

  it('has no address where the browser has no push', async () => expect(await currentEndpoint()).toBeNull());
});

describe('copy and save', () => {
  afterEach(() => vi.unstubAllGlobals());

  it('copies without the clipboard API, as on a plain-HTTP address', async () => {
    vi.stubGlobal('navigator', {});
    let copied = '';
    document.execCommand = vi.fn(() => { copied = (document.querySelector('textarea') as HTMLTextAreaElement).value; return true; });
    expect(await copyText('a\nb')).toBe(true);
    expect(copied).toBe('a\nb');
    expect(document.querySelector('textarea')).toBeNull();
    document.execCommand = vi.fn(() => { throw new Error('no'); });
    expect(await copyText('x')).toBe(false);
  });

  it('saves under a name that every system accepts', () => {
    URL.createObjectURL = () => 'blob:x';
    let name = '';
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) { name = this.download; });
    saveText('Sam: "tab/1".log', 'x');
    expect(name).toBe('Sam_ _tab_1_.log');
    click.mockRestore();
  });
});

it('translates only the errors that are the server\'s own', () => {
  const t = (k: string) => `<${k}>`;
  expect([targetError(t, 'browser_gone'), targetError(t, 'browser_endpoint'), targetError(t, '550 no such user'), targetError(t)]).toEqual(['<n.browserGone>', '<n.browserBad>', '550 no such user', '']);
});
