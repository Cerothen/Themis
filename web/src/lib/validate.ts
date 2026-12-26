import isBase64 from 'validator/es/lib/isBase64';
import isByteLength from 'validator/es/lib/isByteLength';
import isEmail from 'validator/es/lib/isEmail';
import isFQDN from 'validator/es/lib/isFQDN';
import isHexColor from 'validator/es/lib/isHexColor';
import isIn from 'validator/es/lib/isIn';
import isInt from 'validator/es/lib/isInt';
import isIP from 'validator/es/lib/isIP';
import isIPRange from 'validator/es/lib/isIPRange';
import isISO8601 from 'validator/es/lib/isISO8601';
import isLength from 'validator/es/lib/isLength';
import isMACAddress from 'validator/es/lib/isMACAddress';
import isNumeric from 'validator/es/lib/isNumeric';
import isPort from 'validator/es/lib/isPort';
import isTime from 'validator/es/lib/isTime';
import isURL from 'validator/es/lib/isURL';
import isUUID from 'validator/es/lib/isUUID';
import matches from 'validator/es/lib/matches';
import { devicePath } from './devicePath';
import { appStoreId, playId } from './stores';

/**
 * Rules for text a person types. Each answers with an error code of the catalogues (err.*), or ''
 * when the text is fine. None may refuse what the server and the devices can work with: servers on
 * a home network have names without a dot, and phone numbers can be three digits long.
 */
export type Rule = (v: string) => string;

const host = (v: string) => isIP(v) || isFQDN(v, { require_tld: false, allow_underscores: true });
const url = (v: string, protocols: string[]) => isURL(v, { protocols, require_protocol: true, require_tld: false, allow_underscores: true });
const token = /^[!#$%&'*+.^_`|~0-9A-Za-z-]+$/;

/** Nothing typed is fine, unless the field is needed. */
const when = (ok: (v: string) => boolean, code: string): Rule => (v) => (!v.trim() || ok(v.trim()) ? '' : code);

export const rules = {
  any: () => '',
  email: when((v) => isEmail(v, { require_tld: false }), 'email'),
  /** An address with or without a name: Home <home@example.com>. */
  sender: when((v) => isEmail(v, { allow_display_name: true, require_tld: false }), 'email'),
  url: when((v) => url(v, ['http', 'https']), 'url'),
  https: when((v) => url(v, ['https']), 'https'),
  host: when(host, 'host'),
  hostPort: when((v) => { const m = /^(.*):(\d+)$/.exec(v); return v.startsWith('/') || host(v) || (!!m && host(m[1].replace(/^\[|\]$/g, '')) && isPort(m[2])); }, 'host'),
  port: when((v) => isInt(v, { min: 1, max: 65535 }), 'port'),
  /** A domain or a whole ending such as "zip"; subdomains are always included, so no wildcard. */
  domain: when((v) => !isIP(v) && isFQDN(v, { require_tld: false, allow_underscores: true, allow_trailing_dot: true }), 'domain'),
  emailDomain: when((v) => isFQDN(v), 'domain'),
  address: when((v) => isIP(v) || isIPRange(v), 'address'),
  /** Matched on the last ten digits, so any way of writing it will do; service codes have * or #. */
  phone: when((v) => matches(v.replace(/[\s().\-/]/g, ''), /^\+?[\d*#]{2,20}$/), 'phone'),
  androidApp: when((v) => v === 'android' || matches(v, /^[A-Za-z][\w]*(\.[\w]+)+$/), 'package'),
  bundleId: when((v) => matches(v, /^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$/), 'bundle'),
  windowsApp: when((v) => !matches(v, /["<>|?]/) && (!v.includes('*') || matches(v, /^[^*]*[\\/]\*$/)), 'program'),
  /** A store's link or the app's id in it. */
  playApp: when((v) => !!playId(v), 'play'),
  appStoreApp: when((v) => !!appStoreId(v), 'app_store'),
  packageQuery: when((v) => isLength(v, { min: 2, max: 100 }) && !v.startsWith('-'), 'query'),
  /** What winget and Chocolatey call a package. */
  packageId: when((v) => matches(v, /^[A-Za-z0-9][A-Za-z0-9._+/@-]{0,254}$/), 'package_id'),
  ssid: when((v) => isByteLength(v, { min: 1, max: 32 }), 'ssid'),
  /** Of a Bluetooth device or a router. */
  mac: when((v) => isMACAddress(v, { eui: '48' }) && matches(v, /^(..[:-]){5}..$/), 'mac'),
  wpaPassword: when((v) => matches(v, /^[\x20-\x7e]{8,63}$/) || matches(v, /^[0-9a-f]{64}$/i), 'wpa'),
  color: when((v) => isHexColor(v) && isLength(v, { min: 7, max: 7 }), 'color'),
  date: when((v) => isISO8601(v, { strict: true }), 'date'),
  time: when((v) => v === '24:00' || isTime(v, { hourFormat: 'hour24', mode: 'default' }), 'time'),
  /** Numbers that start a game; the largest is that of the server. */
  seed: when((v) => isNumeric(v, { no_symbols: true }) && v.length <= 20, 'number'),
  headerName: when((v) => matches(v, token), 'header'),
  /** One "Name: value" on each line. */
  headers: when((v) => v.split('\n').every((l) => !l.trim() || matches(l, /^\s*[!#$%&'*+.^_`|~0-9A-Za-z-]+\s*:.*$/)), 'headers'),
  /** Names an identity provider uses, without spaces. */
  word: when((v) => matches(v, /^[\x21-\x7e]+$/), 'word'),
  method: when((v) => isIn(v.toUpperCase(), ['GET', 'POST', 'PUT', 'PATCH', 'DELETE']), 'method'),
  network: when((v) => isIn(v, ['udp', 'tcp', 'unix', 'unixgram']), 'network'),
  region: when((v) => matches(v, /^[a-z]{2,}(-[a-z0-9]+)+-\d+$/), 'region'),
  arn: when((v) => matches(v, /^arn:[\w-]+:sns:[\w-]+:\d+:.+$/), 'arn'),
  version: when((v) => matches(v, /^[0-9A-Za-z][\w.+-]{0,63}$/), 'version'),
  username: when((v) => !matches(v, /\s/), 'username'),
  /** Windows' own rule for names of accounts. */
  windowsUser: when((v) => isLength(v, { max: 20 }) && !matches(v, /["/\\[\]:;|=,+*?<>@]/) && !matches(v, /^[. ]+$/), 'windows_user'),
  uuid: when((v) => isUUID(v), 'uuid'),
  folder: when((v) => !matches(v, /[/\\:*?"<>|]/) && v !== '.' && v !== '..', 'folder'),
  wireguard: when(wireguard, 'wireguard'),
} satisfies Record<string, Rule>;
export type RuleName = keyof typeof rules;

/** The same rule for each entry of a list written with commas. */
export const each = (r: Rule): Rule => (v) => v.split(',').map((x) => r(x)).find(Boolean) ?? '';
export const needed = (r: Rule = rules.any): Rule => (v) => (v.trim() ? r(v) : 'required');

/** A tunnel's file: [Interface] with a key and an address, and at least one [Peer] with its key. */
function wireguard(text: string): boolean {
  const key = (v = '') => v.length === 44 && isBase64(v);
  const parts: { name: string; v: Record<string, string> }[] = [];
  for (const raw of text.split('\n')) {
    const line = raw.replace(/#.*$/, '').trim();
    if (!line) continue;
    const head = /^\[(\w+)\]$/.exec(line);
    const pair = /^(\w+)\s*=\s*(.*)$/.exec(line);
    if (head) parts.push({ name: head[1].toLowerCase(), v: {} });
    else if (pair && parts.length) { const v = parts[parts.length - 1].v, k = pair[1].toLowerCase(); v[k] = v[k] ? `${v[k]},${pair[2]}` : pair[2]; }
    else return false;
  }
  const nets = (v?: string) => !!v && v.split(',').every((x) => !rules.address(x));
  const own = parts.filter((p) => p.name === 'interface'), peers = parts.filter((p) => p.name === 'peer');
  return own.length === 1 && key(own[0].v.privatekey) && nets(own[0].v.address) && peers.length > 0
    && peers.every((p) => key(p.v.publickey) && (!p.v.allowedips || nets(p.v.allowedips)) && (!p.v.endpoint || (!rules.hostPort(p.v.endpoint) && isInt(/:(\d+)$/.exec(p.v.endpoint)?.[1] ?? ''))));
}

/** The rule for an app's entry in a software group. */
export const appRule = (os: string): Rule => (os === 'windows' ? rules.windowsApp : os === 'android' ? rules.androidApp : rules.bundleId);

/** The rule for the path of a folder on a device. */
export const pathRule = (os: string): Rule => when((v) => !!devicePath(os, v), os === 'windows' ? 'path_windows' : 'path');

const mail = { from: needed(rules.sender), to: needed(each(rules.sender)) };
const texts = { to: needed(each(rules.phone)) };
const fields: Record<string, Record<string, Rule>> = {
  smtp: { host: needed(rules.host), port: needed(rules.port), ...mail },
  ses: { region: needed(rules.region), ...mail },
  sns: { region: needed(rules.region), topic_arn: needed(rules.arn) },
  mailgun: { domain: needed(rules.emailDomain), ...mail },
  mailtrap: mail,
  sendgrid: mail,
  matrix: { homeserver: needed(rules.url) },
  msteams: { webhook_url: rules.url },
  googlechat: { webhook_url: rules.url },
  mattermost: { url: needed(rules.url) },
  rocketchat: { url: needed(rules.url) },
  bark: { server_url: rules.url },
  twilio: texts,
  plivo: texts,
  textmagic: texts,
  http: { url: needed(rules.url), method: rules.method, headers: rules.headers },
  syslog: { network: rules.network, address: rules.hostPort },
};
/** The rule for one field of a notification service (shared/notify/services.yaml). */
export const serviceRule = (service: string, field: string): Rule => fields[service]?.[field] ?? rules.any;
