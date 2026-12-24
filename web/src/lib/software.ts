import { queryOptions } from '@tanstack/react-query';
import { api, unwrap, type Schemas } from '../api/client';
import { compareVersions } from './versions';

export type Software = Schemas['AppfilesFile'];
export type SoftwareSource = Software['source'];

/** Where the software of each system can come from; the first is offered first. */
export const SOFTWARE_SOURCES: Record<string, SoftwareSource[]> = { android: ['file', 'play'], windows: ['file', 'winget', 'chocolatey'], macos: ['file'], ios: ['appstore'] };
/** What file types each system installs. */
export const INSTALLERS: Record<string, string> = { android: '.apk,.apks,.apkm,.xapk', windows: '.exe,.msi,.msix,.msixbundle,.appx,.appxbundle', macos: '.pkg,.dmg' };

export const softwareQuery = queryOptions({ queryKey: ['app-files'], queryFn: () => unwrap(api.GET('/api/v1/app-files')) });

/** Versions of the same software share this, as on the server. */
export const softwareKey = (f: Software) => `${f.os} ${(f.packageName || f.name).toLowerCase()}`;
/** Which of two versions is newer: by version, and by upload when that is the same. */
export const newerSoftware = (a: Software, b: Software) => (compareVersions(a.version ?? '', b.version ?? '') || a.createdAt.localeCompare(b.createdAt)) > 0;
export const titled = (f: Software) => [f.name, f.version].filter(Boolean).join(' ');

/** One version of each software: the active one if it is among them, else the newest. */
export function oneOfEach(list: Software[]): Software[] {
  const by = new Map<string, Software>();
  for (const f of list) {
    const k = softwareKey(f), had = by.get(k);
    if (!had || f.active || (!had.active && newerSoftware(f, had))) by.set(k, f);
  }
  return [...by.values()];
}
