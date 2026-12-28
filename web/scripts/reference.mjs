// Writes the reference pages of the help from the registries in shared/, so that they never say
// something else than the product does. `npm run docs`; a test fails when they are out of date.
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import GithubSlugger from 'github-slugger';
import { parse } from 'yaml';
import { GAMES } from './games-help.mjs';

const here = fileURLToPath(import.meta.url);
const root = join(dirname(here), '../..');
const read = (p) => parse(readFileSync(join(root, p), 'utf8'));
const OS = { android: 'Android', ios: 'iPhone and iPad', windows: 'Windows', macos: 'macOS' };
const note = (from) => `<!-- Made from ${from} by web/scripts/reference.mjs. Change it there, then run "npm run docs" in web/. -->\n`;
const cell = (s) => String(s).replace(/[\\|]/g, '\\$&').replace(/\s*\n\s*/g, ' ').trim();
const table = (head, rows) => [`| ${head.join(' | ')} |`, `|${head.map(() => ' --- ').join('|')}|`, ...rows.map((r) => `| ${r.map(cell).join(' | ')} |`)].join('\n');
const dot = (s) => (/[.!?]$/.test(s) ? s : `${s}.`);

const LINKED = {
  time: 'Schedules are linked on this tab. See [Schedules and holidays](schedules.md).',
  software: 'Software groups are linked on this tab, each set to On schedule, Always, Limit or Deny. See [Software groups](groups.md#software-groups).',
  home: 'Android only. The tab starts with a preview of what the child sees. The apps come from the software groups on the Software tab. See [The home screen](home-screen.md).',
  web: 'Domain groups are linked on this tab, each with Allow or Deny. See [Domain groups](groups.md#domain-groups).',
  calling: 'Phone groups are linked on this tab, each with Allow or Deny. See [Phone groups](groups.md#phone-groups). Emergency numbers are never blocked, whatever is set here.',
  hardware: 'Hardware groups are linked on this tab. See [Hardware groups](groups.md#hardware-groups).',
  wifi: 'Wi-Fi groups are linked on this tab. See [Wi-Fi groups](groups.md#wi-fi-groups).',
  places: 'Places are linked on this tab: tell me on arrival, on leaving, or both. There is nothing else to set. See [Places](places.md).',
};

function settings() {
  const { tabs, settings: all } = read('shared/policy/settings.yaml');
  const features = new Map(read('shared/capabilities/capabilities.yaml').features.map((f) => [f.id, f.name]));
  const word = (s, v) => (typeof v === 'boolean' ? (v ? 'On' : 'Off') : (s.type === 'app' && !v) || s.type === 'apps' ? s.none : (s.options?.find((o) => o.value === v)?.name ?? `${v}${s.unit ? ` ${s.unit}` : ''}`));
  const first = (s) => (s.default && typeof s.default === 'object' && !Array.isArray(s.default) ? Object.entries(s.default).map(([o, v]) => `${word(s, v)} (${OS[o]})`).join(', ') : word(s, s.default));
  const values = (s) => (s.type === 'bool' ? 'On or off' : s.type === 'enum' ? s.options.map((o) => o.name).join(', ') : s.type === 'app' ? `${s.none}, or an app` : s.type === 'apps' ? 'A list of apps' : `${s.min} to ${s.max}${s.unit ? ` ${s.unit}` : ''}`);
  const parts = tabs.map((t) => {
    const mine = all.filter((s) => s.tab === t.id);
    const bySection = [...new Set(mine.map((s) => s.section))];
    return [`## ${t.name}`, t.group && `In the editor: **${t.group} › ${t.short ?? t.name}**.`, LINKED[t.id], ...bySection.map((sec) => mine.filter((s) => s.section === sec).map((s) => [
      `### ${s.name}`,
      s.help && dot(s.help),
      s.kinds?.length && `*Only in ${s.kinds[0]} policies.*`,
      table(['Under', 'Choices', 'Default', 'Systems', 'Needs'], [[s.section, values(s), first(s), s.os.map((o) => OS[o]).join(', '), s.feature ? `[${features.get(s.feature)}](what-works-where.md)` : 'Nothing special']]),
    ].filter(Boolean).join('\n\n')).join('\n\n'))].filter(Boolean).join('\n\n');
  });
  return `${note('shared/policy/settings.yaml')}
# Every policy setting

What each setting of a policy does, tab by tab as in the policy editor. A setting is **Unset** until you press **Set**; an unset one is decided by the next policy in the list and, in the end, by the default policy of the device's system. The defaults below are what a new server starts with. How the order works is in [How rules work](how-rules-work.md).

The badge beside a setting in the editor shows what it needs on a device. **Needs** names the same feature; [What works where](what-works-where.md) says which devices have it.

Nearly every setting is in child policies and in device policies alike. The few that only one of them has carry a small symbol beside their name in the editor, and a remark here.

${parts.join('\n\n')}
`;
}

function permissions() {
  const { permissions: all } = read('shared/permissions.yaml');
  return `${note('shared/permissions.yaml')}
# Every permission

What a [permission group](users.md#permission-groups) can allow or deny. *Applies to* says what a choice is about: only the children or the devices linked to the same group, or the whole server. A person can do only what a group allows; administrators can do everything. The name in the last column is what an [access token](personal-settings.md#access-tokens) and the [API](api.md) use.

${[...new Set(all.map((p) => p.group))].map((g) => `## ${g}\n\n${table(['Permission', 'Applies to', 'Name in the API'], all.filter((p) => p.group === g).map((p) => [p.name, { child: 'Children', device: 'Devices', server: 'Whole server' }[p.applies], `\`${p.id}\``]))}`).join('\n\n')}
`;
}

const ANDROID = { 26: '8', 27: '8.1', 28: '9', 29: '10', 30: '11', 31: '12', 32: '12L', 33: '13', 34: '14', 35: '15', 36: '16' };
function capabilities() {
  const { features, categories, tiers } = read('shared/capabilities/capabilities.yaml');
  const level = new Map(tiers.map((t) => [t.id, t.name]));
  const android = (a) => (a?.mechanisms ?? []).map((m) => `${level.get(m.tier)}, Android ${ANDROID[m.minSdk]}+`).filter((x, i, l) => l.indexOf(x) === i).join('; ') || 'No';
  const other = (o) => ({ full: 'Yes', partial: 'In part', none: 'No' })[o?.support ?? 'none'];
  const remarks = (f) => [...(f.android?.mechanisms ?? []).map((m, _, l) => m.notes && (l.length > 1 ? `${level.get(m.tier)}: ${m.notes}` : m.notes)), ...['ios', 'windows'].map((o) => f[o]?.notes && `${OS[o]}: ${f[o].notes}`)].filter(Boolean).map((n) => dot(n)).filter((x, i, l) => l.indexOf(x) === i).join(' ');
  return `${note('shared/capabilities/capabilities.yaml')}
# What works where

Which features a device has depends on its system, its version and how much control you gave the app. The web app shows the same as badges beside settings and in the device window under **Status**, **What this device can do**.

## Levels of control on Android

Each level can do everything the ones above it can. How to reach them is in [Add a device](add-a-device.md#2-choose-how-much-control).

${table(['Level', 'What it adds', 'How it is given'], tiers.map((t) => [t.name, t.summary, t.grantedBy]))}

The column **Android** names the lowest level and version that has a feature. A second entry is a better way that a higher level brings. iPhone and iPad follow what is planned in an app that was never tried on a device ([iPhone and iPad](ios.md)); macOS has no app yet, so its column shows what is planned.

${categories.map((c) => `## ${c.name}\n\n${table(['Feature', 'Android', 'Windows', 'iPhone, iPad', 'macOS (planned)', 'Good to know'], features.filter((f) => f.category === c.id).map((f) => [f.name, android(f.android), other(f.windows), other(f.ios), other(f.macos), remarks(f)]))}`).join('\n\n')}
`;
}

/** Where to get what a service asks for. */
const SERVICES = {
  browser: 'Notifications in the browser you are using, also while the page is closed. Press **Notify this browser** on the notifications page; the browser asks for permission and everything is filled in. On an iPhone or iPad, add the web app to the home screen first.',
  smtp: 'Any mail server. The usual port is 587. Many providers want an app password here instead of your normal one.',
  ses: 'An access key of an IAM user that may call `ses:SendEmail`, and a sender address verified in SES.',
  sns: 'An access key that may call `sns:Publish`, and the topic it publishes to.',
  mailgun: 'The sending domain and its API key, from the domain settings in Mailgun.',
  mailtrap: 'An API token of a sending domain, from Settings, API Tokens.',
  sendgrid: 'An API key with the permission Mail Send, and a verified sender.',
  discord: 'Create an application with a bot in the Discord developer portal, copy its token and invite the bot to your server. For the channel id, turn on Developer Mode in Discord, then right-click the channel and choose Copy Channel ID.',
  slack: 'Create an app in your workspace with the bot scope `chat:write`, install it and copy the bot token (`xoxb-…`). Invite the bot to the channel. The channel id is at the bottom of the channel details.',
  telegram: 'Talk to @BotFather to make a bot and get its token. Send the bot a message, then read your chat id from `https://api.telegram.org/bot<token>/getUpdates`.',
  matrix: 'An account for the messages, its access token (in Element: Settings, Help & About, Advanced) and the room id (`!…:server`, in the room settings under Advanced).',
  msteams: 'In the Teams channel add the workflow "Post to a channel when a webhook request is received" and copy its address.',
  googlechat: 'In the space open Apps and integrations, Webhooks, add one and copy its address.',
  mattermost: 'An account that is in the team and in the channels. The channel id is under View Info of the channel.',
  rocketchat: 'A personal access token with its user id, from My Account, Personal Access Tokens.',
  pushover: 'Create an application on pushover.net for the app token. The user key is on your dashboard there.',
  pushbullet: 'An access token from the account settings, and the nicknames of the devices to send to.',
  bark: 'The key the Bark app on your iPhone shows. The server address is only for a Bark server of your own.',
  pagerduty: 'The integration key of a service with an Events API v2 integration.',
  twilio: 'Account SID and auth token from the Twilio console, and a number you rent there.',
  plivo: 'Auth id and token from the Plivo console, and a number you rent there.',
  textmagic: 'Your username and an API key from the API settings.',
  http: 'Sends a JSON object with `title`, `subject` (the same) and `message` to an address of yours. For ntfy use `https://ntfy.sh/your-topic`, for Gotify `https://your-gotify/message?token=…`. Write headers one on each line, as `Name: value`. The method is POST unless you say otherwise.',
  syslog: 'Writes to the log of the server itself, or to another log server with network `udp` or `tcp` and an address such as `10.0.0.2:514`. Only on Linux.',
};
function services() {
  const { services: all } = read('shared/notify/services.yaml');
  const missing = all.filter((s) => !SERVICES[s.id]);
  if (missing.length) throw new Error(`no help for ${missing.map((s) => s.id)}`);
  return `${note('shared/notify/services.yaml')}
# Notification services

Every service a [notification target](notifications.md#targets) can use, what it asks for and where you find that. Secrets are stored encrypted and never shown again; leave a saved one empty to keep it.

> **Note:** An address on your own network, such as a ntfy server at home, is refused until \`security.allowPrivateFetch\` is on in the [configuration](configuration.md#security).

${all.map((s) => `## ${s.name}\n\n${SERVICES[s.id]}${s.id === 'browser' ? '' : `\n\n${table(['Field', 'Needed', 'Remarks'], s.fields.map((f) => [f.name, f.optional ? 'Optional' : 'Yes', [f.secret && 'Kept secret', f.kind === 'list' && 'Several with commas between them', f.kind === 'int' && 'A number'].filter(Boolean).join('. ')]))}`}`).join('\n\n')}
`;
}

/** What the child does in each game. */
/** Rounded down, as the number is a lower limit: 740, 6k+, 2M+. */
export const many = (n) => (n < 1000 ? String(n) : n < 1e6 ? `${Math.floor(n / 1e3)}k+` : n < 1e9 ? `${Math.floor(n / 1e6)}M+` : `${Math.floor(n / 1e9)}B+`);
const slugs = (names) => { const slug = new GithubSlugger(); return names.map((n) => slug.slug(n)); };
const builtIn = () => read('shared/games/registry.yaml').games;
/** The heading of each built-in game in the help, by its key: its window's help opens there. */
export const gameHeadings = () => { const all = builtIn(), ids = slugs(all.map((g) => g.name)); return Object.fromEntries(all.map((g, i) => [g.key, ids[i]])); };

function games() {
  const all = builtIn(), variety = read('shared/games/variety.json'), at = gameHeadings();
  const missing = all.filter((g) => !GAMES[g.key] || !variety[g.key]);
  if (missing.length) throw new Error(`no help or number of questions for ${missing.map((g) => g.key)}`);
  const grade = (n) => (n === -1 ? 'JK' : n === 0 ? 'SK' : n);
  const kinds = { math: 'Mathematics', language: 'Language', coding: 'Coding', spatial: 'Seeing shapes', science: 'Science' };
  const of = (k) => all.filter((g) => g.category === k).sort((a, b) => a.name.localeCompare(b.name));
  const { all: _, ...grades } = variety[all[0].key];
  const section = (g) => { const h = GAMES[g.key], v = variety[g.key]; return `### ${g.name}

${h.what}${g.freeSkips ? ' Skipping it is free from the start.' : ''}

![${g.name} in grade 3](images/game-${g.key}.webp)

- **By grade:** ${h.grades}
- **What it draws from:** ${h.data}
- **Fixed by the seed:** ${h.fixed}.
- **Different questions:** ${many(v.all)} in all grades together.

${table(Object.keys(grades).map((k) => k.replace('G', 'Grade ')), [Object.keys(grades).map((k) => many(v[k]))])}`; };
  return `${note('web/scripts/games-help.mjs, shared/games/registry.yaml and variety.json')}
# Built-in games

${all.length} games come with the server. All of them can earn time and can be put on a child's free-time list, work without internet, and follow the child's grade from JK (about 4 years) to grade 8, along the Ontario curriculum. Press **Try** under **Learning › Games** to play any of them in the browser.

${table(['Game', 'Subject', 'Grades', 'Different questions'], Object.entries(kinds).flatMap(([k, name]) => of(k).map((g) => [`[${g.name}](#${at[g.key]})`, name, `${grade(g.gradeMin)} to ${grade(g.gradeMax)}`, many(variety[g.key].all)])))}

## How rounds are made

Every round comes from a **seed**, a number that decides everything the child has to solve. The same game version, seed, grade and settings always give the same question, the same answer and the same layout. That is how a [replay](reports.md#replay) shows exactly what the child saw, and why **Try** can show it again. The child's own moves are not decided by the seed; they are saved with the round. Only decoration, such as confetti, is left to chance.

The seeds of a child count up for each game, and lists such as words, sentences and stories are dealt like cards from a shuffled deck: a child sees everything in a list once before any of it comes back.

**Different questions** is an estimate. Many rounds of each grade are played by a program that sees how often the same question comes back. It is a lower limit, rounded down: 6k+ means at least 6,000 and 2M+ at least two million. Another order of the answers, other wrong answers, or another name in a story do not count as a different question. A low number for the youngest is on purpose: they learn by meeting the same few things again.

## How they behave

- A wrong try shakes and gives a hint. Most games allow two or three tries; those with one obvious answer end at the first miss.
- Everything works with taps; dragging is never the only way.
- In JK to grade 2 the task is read aloud and each word lights up as it is said.
- A calculator is offered where working something out is only a step on the way, never in drill games and not in JK and SK.
- **Free skips** means that skipping costs nothing. It is on from the start for games that depend on hearing a word well. Change it in the game's settings ([Games](learning.md#games)).
- Every built-in game can be downloaded, changed and uploaded again to replace the original ([Custom games](custom-games.md#change-a-built-in-game)).

${Object.entries(kinds).map(([k, name]) => `## ${name}\n\n${of(k).map(section).join('\n\n')}`).join('\n\n')}
`;
}

export const documents = () => ({
  'docs/guide/settings-reference.md': settings(),
  'docs/guide/permissions.md': permissions(),
  'docs/guide/what-works-where.md': capabilities(),
  'docs/guide/notification-services.md': services(),
  'docs/guide/built-in-games.md': games(),
});

if (process.argv[1] === here) {
  for (const [p, text] of Object.entries(documents())) writeFileSync(join(root, p), text);
  writeFileSync(join(root, 'web/src/help/games.json'), `${JSON.stringify(gameHeadings(), null, 2)}\n`);
}
