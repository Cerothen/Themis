import { describe, expect, it } from 'vitest';
import { ApiError, errorText } from './errors';

describe('errorText', () => {
  it('uses the translated code when the server adds nothing', () => {
    expect(errorText(new ApiError(409, 'conflict', 'conflict'))).toBe('This conflicts with a saved item.');
  });
  it('adds what is wrong with the values', () => {
    expect(errorText(new ApiError(422, 'invalid', 'validation failed', [{ location: 'body.name', message: 'expected length >= 1' }]))).toBe('Fill this in.');
    expect(errorText(new ApiError(422, 'invalid', 'a window that allows earning needs an earning'))).toContain('needs an earning');
  });
  it('says when the server cannot be reached', () => {
    expect(errorText(new TypeError('Failed to fetch'))).toBe('The server is not available.');
  });
});
