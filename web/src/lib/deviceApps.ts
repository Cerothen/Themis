import type { Schemas } from '../api/client';

export type ManagerId = 'winget' | 'chocolatey' | 'unigetui';
export interface Manager { id: ManagerId; installed: boolean; error?: string }
/** What a computer lists as installed: a package, or with "manual" a program that no package manager knows. */
export interface Package { manager: ManagerId | 'manual'; id: string; name: string; version?: string; available?: string; /** Its ids in the device's list of apps. */ apps?: string[] }
export interface PackageList { managers?: Manager[]; packages?: Package[] }

export type Installed = Schemas['DevicesInstalledApp'];
export type Required = Schemas['RequiredApp'];
/** An app of the device, one that its software groups ask for, a package, or several of these at once. */
export interface AppRow extends Installed {
  key: string;
  required?: Required;
  missing?: boolean;
  pkg?: Package;
  /** Only the package manager or Windows' list of programs knows it, so the rules can't name it. */
  listed?: boolean;
}

const low = (s: string) => s.toLowerCase();

/** Product names, the same in every language. */
export const MANAGERS: Record<ManagerId, string> = { winget: 'winget', chocolatey: 'Chocolatey', unigetui: 'UniGetUI' };
/** A package's manager; with UniGetUI the one behind it. */
export const managerOf = (p: Package) => (p.manager === 'manual' ? '' : p.manager === 'unigetui' ? `${p.id.split('/')[0]} (UniGetUI)` : MANAGERS[p.manager]);
/** Windows calls an app of the Store by its name and a code of 13 characters. */
export const fromStore = (id: string) => /^[a-z0-9.-]+_[a-z0-9]{13}$/i.test(id);

/**
 * The apps on a device, each once: with its package where the computer told about packages, and
 * after them those its groups ask for that are not there. Apps without a window only show with all,
 * unless they are the only thing a package has in the list.
 */
export function mergeApps(installed: Installed[], required: Required[], packages: Package[], all: boolean): AppRow[] {
  const asked = new Map(required.map((r) => [low(r.package), r]));
  const here = new Map(installed.map((a) => [low(a.package), a]));
  const names = new Map<string, string[]>();
  for (const a of installed) if (a.launchable && a.label) names.set(low(a.label), [...(names.get(low(a.label)) ?? []), low(a.package)]);
  const of = new Map<string, Package>();
  const shown = new Set<string>();
  const alone: AppRow[] = [];
  const known = (p: Package) => (p.apps ?? []).map(low).filter((id) => here.has(id));
  const claim = (p: Package, ids: string[]) => {
    const free = ids.filter((id) => !of.has(id));
    if (!free.length) return false;
    for (const id of free) of.set(id, p);
    if (!free.some((id) => here.get(id)!.launchable)) shown.add(free[0]);
    return true;
  };
  // First those that name their apps; the rest, also all from an older app on the computer, by the name.
  for (const exact of [true, false]) {
    for (const p of packages) {
      const ids = known(p);
      if (!!ids.length !== exact) continue;
      if (claim(p, exact ? ids : p.manager === 'unigetui' ? [] : names.get(low(p.name)) ?? [])) continue;
      alone.push({ key: `${p.manager} ${p.id}`, package: p.id, label: p.name, version: p.version, launchable: false, system: false, listed: true, pkg: p });
    }
  }
  const missing = required.filter((r) => !here.has(low(r.package)) && !r.installedVersion && !['installed', 'outdated'].includes(r.state));
  return [
    ...missing.map((r) => ({ key: r.package, package: r.package, label: r.name, launchable: true, system: false, required: r, missing: true })),
    ...installed.filter((a) => all || a.launchable || asked.has(low(a.package)) || shown.has(low(a.package))).map((a) => {
      const pkg = of.get(low(a.package));
      return { ...a, key: a.package, version: pkg?.version || a.version, required: asked.get(low(a.package)), pkg };
    }),
    ...alone,
  ];
}
