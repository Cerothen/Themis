import { describe, expect, it } from 'vitest';
import { toCsv } from './csv';

describe('toCsv', () => {
  it('quotes, neutralises formulas and skips nested values', () => {
    const csv = toCsv([
      { day: '2026-12-15', seconds: 600, app: 'Block, Builder', meta: { x: 1 } },
      { day: '2026-12-16', url: '=HYPERLINK("x")', note: 'say "hi"' },
    ]);
    expect(csv).toBe(
      'day,seconds,app,url,note\r\n' + '2026-12-15,600,"Block, Builder",,\r\n' + '2026-12-16,,,"\'=HYPERLINK(""x"")","say ""hi"""\r\n',
    );
  });
  it('writes a header only for no rows', () => {
    expect(toCsv([])).toBe('\r\n');
  });
});
