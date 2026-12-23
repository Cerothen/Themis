import { expect, test } from 'vitest';
import { versionState } from './versions';

test('an app is old, another one, or as it should be', () => {
  expect(versionState('d26.12.230550', 'd26.12.230700')).toBe('old');
  expect(versionState('d26.12.230700', 'd26.12.220942')).toBe('other');
  expect(versionState('d26.12.220942', 'w26.12.220942')).toBe('');
  expect(versionState('d26.12.220942', undefined)).toBe('');
  expect(versionState('', 'd26.12.220942')).toBe('');
});
