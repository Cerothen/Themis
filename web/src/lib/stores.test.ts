import { expect, test } from 'vitest';
import { appStoreId, playId } from './stores';

test('a store link or its id names an app', () => {
  expect(playId('https://play.google.com/store/apps/details?id=org.example.app&hl=en')).toBe('org.example.app');
  expect(playId(' org.example.app ')).toBe('org.example.app');
  expect(playId('example')).toBe('');
  expect(playId('https://play.google.com/store/search?q=app')).toBe('');
  expect(appStoreId('https://apps.apple.com/ca/app/some-app/id1234567890?mt=8')).toBe('1234567890');
  expect(appStoreId('1234567890')).toBe('1234567890');
  expect(appStoreId('https://apps.apple.com/ca/app/123')).toBe('');
});
