import { describe, expect, it } from 'vitest';
import { devicePath, homePath, joinPath, parentPath } from './devicePath';

describe('paths of a device', () => {
  it('takes every usual way to write a Windows path', () => {
    for (const v of ['C:/test/Testing', '/c:/test/Testing', 'c:\\test\\Testing\\', '"C:\\test\\Testing"', ' C://test/./x/../Testing ']) expect(devicePath('windows', v)).toBe('C:/test/Testing');
    for (const v of ['C:', '/C:', 'c:/', '/C:/', 'C:\\', 'C:/..']) expect(devicePath('windows', v)).toBe('C:/');
    expect(devicePath('windows', '/')).toBe('/');
    for (const v of ['', 'Users', '/Users', 'C:Users', '\\\\nas\\share', 'C:/a:b', 'C:/a*']) expect(devicePath('windows', v)).toBeNull();
  });
  it('takes full paths on Android', () => {
    expect(devicePath('android', '/sdcard/Download/')).toBe('/sdcard/Download');
    expect(devicePath('android', '/')).toBe('/');
    expect(devicePath('android', '/sdcard/a: b')).toBe('/sdcard/a: b');
    for (const v of ['', 'Download', 'C:/Users']) expect(devicePath('android', v)).toBeNull();
  });
  it('goes up to the drives and down again', () => {
    expect(parentPath(homePath('windows'))).toBe('C:/');
    expect(parentPath('C:/')).toBe('/');
    expect(parentPath('/')).toBe('/');
    expect(parentPath('C:/a/b')).toBe('C:/a');
    expect(joinPath('windows', '/', 'D:')).toBe('D:/');
    expect(joinPath('windows', 'D:/', 'Games')).toBe('D:/Games');
    expect(parentPath('/storage')).toBe('/');
    expect(joinPath('android', '/', 'storage')).toBe('/storage');
    expect(joinPath('android', '/storage', 'emulated')).toBe('/storage/emulated');
  });
});
