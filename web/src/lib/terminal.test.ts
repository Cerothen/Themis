import { expect, test } from 'vitest';
import { LineEditor, fromBase64, toBase64 } from './terminal';

test('bytes survive the way there and back', () => {
  const b = new TextEncoder().encode('é ✓ \x00');
  expect([...fromBase64(toBase64(b))]).toEqual([...b]);
});

test('whole lines, corrections and the last lines again', () => {
  const l = new LineEditor();
  expect(l.type('lx')).toEqual({ echo: 'lx', send: '' });
  expect(l.type('\x7f')).toEqual({ echo: '\b \b', send: '' });
  expect(l.type('s\r')).toEqual({ echo: 's\r\n', send: 'ls\n' });
  expect(l.type('pwd\r\nid')).toEqual({ echo: 'pwd\r\nid', send: 'pwd\n' });
  expect(l.type('\x03')).toEqual({ echo: '^C\r\n', send: '\x03\n' });
  expect(l.type('\x1b[A').echo).toBe('pwd');
  expect(l.type('\x1b[A').echo).toBe('\b \b\b \b\b \bls');
  expect(l.type('\r').send).toBe('ls\n');
  expect(l.type('\x1b[C')).toEqual({ echo: '', send: '' });
});
