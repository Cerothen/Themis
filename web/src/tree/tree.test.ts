import { describe, expect, it } from 'vitest';
import { appTree, searchIndex, validateTree, allowed } from './index';

describe('appTree', () => {
  it('has unique ids at every level', () => {
    expect(validateTree(appTree)).toEqual([]);
  });
  it('indexes every page, tab, card and section', () => {
    const idx = searchIndex(appTree);
    expect(idx.find((e) => e.label === 'Capability matrix')?.path).toEqual(['Devices', 'Capability matrix']);
  });
  it('gates by role', () => {
    expect(allowed('viewer', 'admin')).toBe(false);
    expect(allowed('admin', 'approver')).toBe(true);
    expect(allowed(undefined, undefined)).toBe(false);
  });
});
