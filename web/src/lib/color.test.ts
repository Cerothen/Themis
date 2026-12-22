import { describe, expect, it } from 'vitest';
import { contrast, PALETTE, textOn } from './color';

describe('textOn', () => {
  it('picks readable text for every palette colour', () => {
    for (const c of PALETTE) expect(contrast(c, textOn(c))).toBeGreaterThanOrEqual(4.5);
  });
  it('picks black on yellow and white on navy', () => {
    expect(textOn('#ffeb3b')).toBe('#000000');
    expect(textOn('#0b1020')).toBe('#ffffff');
  });
});
