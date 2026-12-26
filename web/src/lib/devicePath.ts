/**
 * Paths of a device's files. They are written with "/" on every system: C:/Users on Windows,
 * where "/" alone stands for the list of drives, and /storage/emulated/0 on Android.
 */

/** Where the list of files starts. */
export const homePath = (os: string) => (os === 'windows' ? 'C:/Users' : '/storage/emulated/0');

/** The one way to write a typed path, or null when it can't be one of this system. */
export function devicePath(os: string, typed: string): string | null {
  let v = typed.trim();
  let root = '/';
  if (os === 'windows') {
    // Windows' own "Copy as path" puts quotes around it.
    v = v.replace(/^"(.*)"$/, '$1').replace(/\\/g, '/');
    if (v === '/') return v;
    // Both C:/Users and /C:/Users, but no network shares or paths without a drive.
    const m = /^\/?([a-z]):(\/.*)?$/i.exec(v);
    if (!m || /[:*?"<>|]/.test(m[2] ?? '')) return null;
    root = `${m[1].toUpperCase()}:/`;
    v = m[2] ?? '';
  } else if (!v.startsWith('/')) return null;
  const parts: string[] = [];
  for (const p of v.split('/')) {
    if (p === '..') parts.pop();
    else if (p && p !== '.') parts.push(p);
  }
  return root + parts.join('/');
}

export const joinPath = (os: string, dir: string, name: string) => {
  const path = `${dir.replace(/\/$/, '')}/${name}`;
  // Below the list of drives comes a drive, whose own folder needs its slash.
  return os === 'windows' && dir === '/' ? `${name.replace(/\/$/, '')}/` : path;
};

/** The folder above; above a drive is the list of drives. */
export function parentPath(dir: string): string {
  if (/^([a-z]:)?\/$/i.test(dir)) return '/';
  const up = dir.slice(0, dir.lastIndexOf('/'));
  return !up || /^[a-z]:$/i.test(up) ? `${up}/` : up;
}
