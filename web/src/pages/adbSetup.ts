import type { Adb } from '@yume-chan/adb';
import guide from '../../../shared/guides/device-owner.json';

/** Commands and checks from shared/guides/device-owner.json with the package filled in. */
export function fill(template: string, pkg: string = guide.defaultPackage): string {
  return template.replaceAll('{{package}}', pkg);
}

export const setupCommands = (pkg?: string) => guide.commands.map((c) => ({ ...c, command: fill(c.command, pkg) }));

/** What the wizard learns about the tablet before changing anything. */
export interface Preflight {
  model: string;
  sdk: number;
  accounts: string[];
  users: number;
  installed: boolean;
  ownerSet: boolean;
}

/** Parses `dumpsys account`: the "Accounts: N" header and each `Account {name=..., type=...}` line. */
export function parseAccounts(out: string): string[] {
  const names: string[] = [];
  for (const m of out.matchAll(/Account \{name=([^,]*), type=([^}]*)\}/g)) {
    const label = `${m[1]} (${m[2]})`;
    if (!names.includes(label)) names.push(label);
  }
  return names;
}

export function parseUsers(out: string): number {
  return (out.match(/UserInfo\{/g) ?? []).length;
}

/** Whether `dumpsys device_policy` names this package as device owner. */
export function isOwner(out: string, pkg: string): boolean {
  const i = out.search(/Device Owner:/i);
  return i >= 0 && out.slice(i, i + 400).includes(pkg);
}

/** Output from a shell command that means it failed. */
export function looksFailed(out: string): boolean {
  return /\b(error|exception|failure|not allowed|unknown command|unknown permission|not found)\b/i.test(out);
}

export async function sh(adb: Adb, cmd: string): Promise<string> {
  return (await adb.subprocess.noneProtocol.spawnWaitText(cmd)).trim();
}

export async function preflight(adb: Adb, pkg: string): Promise<Preflight> {
  const [model, sdk, accounts, users, installed, owner] = await Promise.all([
    sh(adb, 'getprop ro.product.model'),
    sh(adb, 'getprop ro.build.version.sdk'),
    sh(adb, fill(guide.checks.accounts, pkg)),
    sh(adb, fill(guide.checks.users, pkg)),
    sh(adb, fill(guide.checks.installed, pkg)),
    sh(adb, fill(guide.checks.owner, pkg)),
  ]);
  return {
    model,
    sdk: Number(sdk),
    accounts: parseAccounts(accounts),
    users: parseUsers(users),
    installed: installed.startsWith('package:'),
    ownerSet: isOwner(owner, pkg),
  };
}

export { guide };
