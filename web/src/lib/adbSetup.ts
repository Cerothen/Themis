import type { Adb } from '@yume-chan/adb';
import guide from '../../../shared/guides/device-owner.json';

/** Commands and checks from shared/guides/device-owner.json with the package filled in. */
export function fill(template: string, pkg: string): string {
  return template.replaceAll('{{package}}', pkg);
}

export const setupCommands = (pkg: string) => guide.commands.map((c) => ({ ...c, command: fill(c.command, pkg) }));

/** What the wizard learns about the tablet before changing anything. */
export interface Preflight {
  model: string;
  sdk: number;
  accounts: string[];
  /** Beside the main one, which can't be removed. */
  extraUsers: AndroidUser[];
  installed: boolean;
  ownerSet: boolean;
  /** This app under names other servers gave it, or this one before. */
  copies: string[];
  /** The root manager's name, '' when there is only root itself, null when there is none. */
  root: string | null;
}

export interface AndroidUser { id: string; name: string }

/** Parses `dumpsys account`: the "Accounts: N" header and each `Account {name=..., type=...}` line. */
export function parseAccounts(out: string): string[] {
  const names: string[] = [];
  for (const m of out.matchAll(/Account \{name=([^,]*), type=([^}]*)\}/g)) {
    const label = `${m[1]} (${m[2]})`;
    if (!names.includes(label)) names.push(label);
  }
  return names;
}

/** The users of `pm list users` other than the main one. */
export function parseUsers(out: string): AndroidUser[] {
  return [...out.matchAll(/UserInfo\{(\d+):(.*?):[0-9a-f]+\}/gi)].filter((m) => m[1] !== '0').map((m) => ({ id: m[1], name: m[2] }));
}

/** Whether `dumpsys device_policy` names this package as device owner. */
export function isOwner(out: string, pkg: string): boolean {
  const i = out.search(/Device Owner:/i);
  // With the slash: the class after it has the same name in every copy of the app.
  return i >= 0 && out.slice(i, i + 400).includes(`${pkg}/`);
}

/** The packages whose administrator is this app's, whatever a server named them. */
export function parseCopies(out: string): string[] {
  return [...new Set([...out.matchAll(/([\w.]+)\/([\w.]+)/g)].filter((m) => (m[2].startsWith('.') ? m[1] + m[2] : m[2]) === guide.components.receiver).map((m) => m[1]))];
}

export function rootManager(packages: string, su: string) {
  return guide.root.managers.find((m) => packages.split(/\s+/).includes(`package:${m.package}`)) ?? (su.startsWith('/') ? { name: '', package: '', asks: true } : null);
}

/** Output from a shell command that means it failed. */
export function looksFailed(out: string): boolean {
  return /\b(error|exception|failure|not allowed|unknown command|unknown permission|not found)\b/i.test(out);
}

export async function sh(adb: Adb, cmd: string): Promise<string> {
  return (await adb.subprocess.noneProtocol.spawnWaitText(cmd)).trim();
}

export async function preflight(adb: Adb, pkg: string): Promise<Preflight> {
  const [model, sdk, accounts, users, installed, owner, copies, packages, su] = await Promise.all([
    sh(adb, 'getprop ro.product.model'),
    sh(adb, 'getprop ro.build.version.sdk'),
    sh(adb, fill(guide.checks.accounts, pkg)),
    sh(adb, fill(guide.checks.users, pkg)),
    sh(adb, fill(guide.checks.installed, pkg)),
    sh(adb, fill(guide.checks.owner, pkg)),
    sh(adb, guide.checks.copies),
    sh(adb, guide.checks.packages),
    sh(adb, guide.checks.su),
  ]);
  return {
    model,
    sdk: Number(sdk),
    accounts: parseAccounts(accounts),
    extraUsers: parseUsers(users),
    installed: installed.startsWith('package:'),
    ownerSet: isOwner(owner, pkg),
    copies: parseCopies(copies).filter((c) => c !== pkg),
    root: rootManager(packages, su)?.name ?? null,
  };
}

type Run = (cmd: string) => Promise<string>;

/**
 * Takes copies of the app off the device. The one in full control must let go first, which only it
 * can do: `release` has the server ask it. Returns the copy that didn't let go, or ''.
 */
export async function removeCopies(run: Run, copies: string[], release?: () => Promise<unknown>, pauseMs = 2000, tries = 45): Promise<string> {
  const inControl = async () => {
    const out = await run(guide.checks.owner);
    return copies.find((c) => isOwner(out, c)) ?? '';
  };
  let holds = await inControl();
  if (holds && release) {
    await release();
    for (let i = 0; i < tries && holds; i++) {
      await new Promise((r) => setTimeout(r, pauseMs));
      holds = await inControl();
    }
  }
  if (holds) return holds;
  for (const c of copies) {
    // It may have removed itself already.
    const out = await run(fill(guide.remove.app, c));
    if ((await run(fill(guide.checks.installed, c))).startsWith('package:')) throw new Error(out);
  }
  return '';
}

/** What a receiver of the app answered to `am broadcast`: '' when it worked, else why not. */
const answer = (out: string) => (/result=1\b/.test(out) ? '' : out.match(/data="(.*)"/s)?.[1] || out);

/** Has the app ask for root. Returns '' when somebody gave it. */
export const askForRoot = async (run: Run, pkg: string) => answer(await run(fill(guide.root.ask, pkg)));

/** The access points of the Wi-Fi that `cmd wifi status` says is connected, the one in use last. */
export function accessPoints(status: string, scan: string): string[] {
  const now = status.match(/SSID: (.*?), BSSID: ((?:[0-9a-f]{2}:){5}[0-9a-f]{2})/i);
  if (!now) return [];
  const ssid = now[1].replace(/^"(.*)"$/, '$1');
  const others = [...scan.matchAll(/^\s*((?:[0-9a-f]{2}:){5}[0-9a-f]{2})\s+\d+\s+\S+\s+\S+\s+(.*?)\s+\[/gim)].filter((m) => m[2] === ssid).map((m) => m[1]);
  return [...new Set(others)].filter((b) => b !== now[2]).concat(now[2]);
}

/** Pairs the app with the device's own wireless debugging. Returns '' or why not: 'no_wifi' or a message. */
export async function pairOverCable(run: Run, pkg: string): Promise<string> {
  const p = guide.pairing;
  const points = accessPoints(await run(p.status), await run(p.scan));
  if (!points.length) return 'no_wifi';
  const code = Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('');
  const put = (s: string) => fill(s, pkg).replaceAll('{{service}}', `setup-${code.slice(0, 6)}`).replaceAll('{{code}}', code.slice(6));
  await run(p.off);
  try {
    for (const b of points) await run(p.trust.replace('{{bssid}}', b));
    await run(put(p.open));
    return answer(await run(put(p.pair)));
  } finally {
    await run(p.off);
  }
}

export { guide };
