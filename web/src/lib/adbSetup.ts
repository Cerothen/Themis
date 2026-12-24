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

/** The access points of the Wi-Fi that `cmd wifi status` says is connected, the one in use last. */
export function accessPoints(status: string, scan: string): string[] {
  const now = status.match(/SSID: (.*?), BSSID: ((?:[0-9a-f]{2}:){5}[0-9a-f]{2})/i);
  if (!now) return [];
  const ssid = now[1].replace(/^"(.*)"$/, '$1');
  const others = [...scan.matchAll(/^\s*((?:[0-9a-f]{2}:){5}[0-9a-f]{2})\s+\d+\s+\S+\s+\S+\s+(.*?)\s+\[/gim)].filter((m) => m[2] === ssid).map((m) => m[1]);
  return [...new Set(others)].filter((b) => b !== now[2]).concat(now[2]);
}

/** Pairs the app with the device's own wireless debugging. Returns '' or why not: 'no_wifi' or a message. */
export async function pairOverCable(run: (cmd: string) => Promise<string>, pkg: string): Promise<string> {
  const p = guide.pairing;
  const points = accessPoints(await run(p.status), await run(p.scan));
  if (!points.length) return 'no_wifi';
  const code = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('');
  const put = (s: string) => fill(s, pkg).replaceAll('{{service}}', `setup-${code.slice(0, 6)}`).replaceAll('{{code}}', code.slice(6));
  await run(p.off);
  try {
    for (const b of points) await run(p.trust.replace('{{bssid}}', b));
    await run(put(p.open));
    const out = await run(put(p.pair));
    if (/result=1\b/.test(out)) return '';
    return out.match(/data="(.*)"/s)?.[1] || out;
  } finally {
    await run(p.off);
  }
}

export { guide };
