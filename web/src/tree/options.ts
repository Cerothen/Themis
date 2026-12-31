import type { Ent } from '../entities/rest';

/**
 * The options on the pages and in the editors, for Ctrl+K: page › tab › option. An option is named
 * by the key of the label it has on the screen, which is also how it is found there (lib/findOption),
 * with the id of the text of its (i). A test fails if a field is neither here nor in NOT_LISTED.
 * The settings of policies and the features of hardware groups come from their registries.
 */
export interface Place {
  /** page/tab of the tree. */
  page?: string;
  /** Kind of the item whose editor has it. */
  kind?: string;
  /** Tab of the editor or of the personal settings. */
  tab?: string;
  /** Needed beside what the page or the kind needs. */
  perm?: string;
  /** Items that have it, where not all do. */
  fits?: (item: Ent) => boolean;
  /** Label key: id of the explanation under "info", or ''. */
  options: Record<string, string>;
}

const on = (...os: string[]) => (item: Ent) => os.includes(String(item.os));

export const PLACES: Place[] = [
  // Pages
  { page: 'children/requests', options: { 'req.showAnswered': '' } },
  { page: 'reports/usage', options: { 'rep.showSystem': '' } },
  { page: 'reports/policy', options: { 'rep.triggered': 'testActive', 'rep.at': 'testAt', 'rep.app': 'testApp', 'rep.domain': 'domain', 'rep.number': 'phone', 'rep.network': 'ssid' } },
  { page: 'settings/server', options: { 'f.editLockMinutes': 'editLockMinutes', 'f.expireDays': '', 'f.wipeOnExpiry': 'wipeOnExpiry', 'f.ntpServer': 'ntpServer', 'ops.health': '', 'ops.backups': '', 'ops.scheduled': '', 'ops.frequency': '', 'ops.keep': '', 'ops.includeMedia': 'includeMedia', 'ops.passphrase': 'passphrase', 'f.retention': '', 'f.certAuthority': '' } },
  { page: 'settings/branding', options: { 'brand.names': 'brandName', 'brand.short': 'brandShort', 'brand.loginText': 'brandLogin', 'brand.logo': '', 'brand.wordmark': '', 'brand.background': '' } },
  { page: 'settings/updates', options: { 'up.version': '', 'up.mode': '', 'up.interval': 'checkEvery', 'up.previews': '', 'up.agents': '', 'up.others': '' } },
  { page: 'settings/sign-in', options: { 'sso.oidc': '', 'sso.oidcOn': '', 'sso.issuer': '', 'sso.clientId': 'clientId', 'sso.clientSecret': 'clientSecret', 'sso.autoCreateUsers': '', 'sso.linkByEmail': '', 'sso.domains': '', 'sso.endSessionLogout': '', 'sso.buttonLabel': '', 'sso.scopes': 'scopes', 'sso.groupsClaim': 'groupsClaim', 'sso.usernameClaim': 'usernameClaim', 'sso.emailClaim': 'emailClaim', 'sso.forward': '', 'sso.forwardOn': '', 'sso.proxies': '' } },
  { page: 'settings/agents', options: { 'ops.signing': '', 'ops.ownKey': '', 'ops.keyPassword': 'keyPassword', 'ops.upload': '', 'ops.file': 'agentFile', 'ops.name': '' } },

  // Children
  { kind: 'child', tab: 'general', options: { 'f.grade': 'grade', 'f.birthYear': 'birthYear', 'f.avatarSymbol': '' } },
  { kind: 'child', tab: 'time', options: { 'kid.time': '', 'kid.temp': '' } },
  { kind: 'child', tab: 'rules', options: { 'f.childPolicies': '', 'f.earningOverride': 'earningOverride' } },
  { kind: 'child', tab: 'access', options: { 'f.reducedMotion': 'reducedMotion', 'f.colorblind': 'colorblindMode', 'f.highContrast': 'highContrast', 'kid.signIn': '', 'kid.signInWith': 'signInWith' } },
  { kind: 'child', tab: 'data', options: { 'ops.collected': '' } },
  { kind: 'chore', options: { 'f.rewardSeconds': 'rewardSeconds', 'f.choreKind': 'choreKind', 'f.days': '', 'f.forChildren': '' } },

  // Devices
  { kind: 'device', tab: 'status', options: { 'dev.canDo': '' } },
  { kind: 'device', tab: 'rules', fits: (d) => !d.parentId, options: { 'f.loginMode': 'loginMode', 'f.defaultChildLabel': '', 'f.devicePolicies': '' } },
  { kind: 'device', tab: 'rules', fits: (d) => !d.parentId && d.os === 'windows', options: { 'dev.users': '', 'dev.newUser': '' } },
  { kind: 'device', tab: 'actions', perm: 'devices.command', options: { 'dev.pause': '', 'dev.pauseFor': 'pauseFor', 'dev.message': '', 'dev.fullScreen': 'fullScreen' } },
  { kind: 'device', tab: 'actions', perm: 'devices.command', fits: (d) => d.os !== 'ios', options: { 'vol.title': '' } },
  { kind: 'device', tab: 'actions', perm: 'admin', options: { 'dev.lockPassword': '' } },
  { kind: 'device', tab: 'actions', perm: 'devices.pin', options: { 'dev.pin': '' } },
  { kind: 'device', tab: 'actions', perm: 'devices.remove', options: { 'dev.offboard': '' } },
  { kind: 'device', tab: 'actions', perm: 'devices.erase', options: { 'dev.wipe': '' } },
  { kind: 'device', tab: 'screen', perm: 'devices.screen', options: { 'dev.live': '', 'dev.screenshots': '' } },
  { kind: 'device', tab: 'apps', fits: (d) => !d.parentId && on('android', 'windows', 'ios')(d), options: { 'sw.keep': '' } },
  { kind: 'device', tab: 'apps', options: { 'inst.title': '' } },
  { kind: 'device', tab: 'network', options: { 'dev.wireguard': '' } },

  // Policies: the links; the settings are in the registry
  { kind: 'policy', tab: 'triggers', fits: (p) => !p.isDefault, options: { 'trg.when': '' } },
  { kind: 'policy', tab: 'time', options: { 'f.schedules': '' } },
  { kind: 'policy', tab: 'software', options: { 'f.softwareGroups': 'softwareAction' } },
  { kind: 'policy', tab: 'web', options: { 'f.domainGroups': '' } },
  { kind: 'policy', tab: 'calling', options: { 'f.phoneGroups': '' } },
  { kind: 'policy', tab: 'hardware', options: { 'f.hardwareGroups': '' } },
  { kind: 'policy', tab: 'wifi', options: { 'f.wifiGroups': '' } },
  { kind: 'policy', tab: 'places', options: { 'f.placesLinked': '' } },

  // Groups
  { kind: 'software-group', tab: 'apps', options: { 'f.addApp': '' } },
  { kind: 'wifi-group', tab: 'networks', options: { 'f.ssid': 'ssid', 'f.hidden': 'wifiHidden', 'f.autoJoin': 'autoJoin' } },
  { kind: 'domain-group', tab: 'domains', options: { 'f.domain': 'domain' } },
  { kind: 'domain-group', tab: 'source', options: { 'f.sourceUrl': 'sourceUrl', 'f.sourceFormat': 'sourceFormat', 'f.refreshHours': 'refreshHours' } },
  { kind: 'phone-group', tab: 'numbers', options: { 'f.number': 'phone' } },
  { kind: 'schedule', tab: 'windows', options: { 'f.start': 'windowTimes', 'f.end': '', 'f.limitMinutes': 'windowLimit', 'f.canEarn': 'canEarn', 'f.earning': '', 'f.allowBank': 'allowBank', 'f.lockStatusBar': 'lockStatusBar', 'f.allowedApps': '' } },
  { kind: 'holiday', options: { 'f.startDate': '', 'f.endDate': 'holidayEnd', 'f.behavior': 'behavior', 'f.weekday': 'weekday' } },
  { kind: 'place', tab: 'place', options: { 'f.address': 'address', 'f.lat': 'lat', 'f.lon': 'lon', 'f.radiusM': 'radiusM' } },

  // Learning
  { kind: 'game', tab: 'settings', options: { 'f.freeSkips': '' } },
  { kind: 'game', tab: 'settings', fits: (g) => g.type === 'custom', options: { 'cg.settings': '' } },
  { kind: 'game-group', tab: 'games', options: { 'f.autoAddEducation': '', 'f.autoAddArcade': '' } },
  { kind: 'earning', tab: 'rewards', options: { 'f.secondsPerCorrect': 'secondsPerCorrect', 'f.maxMinutes': 'maxMinutesPerWindow', 'f.skips': 'skips', 'f.skipWindow': 'skipWindowMinutes', 'f.minSeconds': 'minSeconds', 'f.bankable': 'bankable', 'f.arcadeToLearning': 'arcadeToLearning' } },
  { kind: 'earning', tab: 'mix', options: { 'f.repeatPenalty': 'repeatPenaltyPct', 'f.repeatForget': 'repeatForgetAfter' } },

  // Accounts
  { kind: 'user', options: { 'f.email': 'email', 'f.isAdmin': 'isAdmin', 'f.disabled': '', 'sec.resetPassword': '', 'f.permissionGroups': '' } },
  { kind: 'group', tab: 'general', options: { 'f.idpClaim': 'idpClaim' } },
  { kind: 'group', tab: 'links', options: { 'nav.children': '', 'nav.devices': '' } },

  // Personal settings
  { tab: 'general', options: { 'personal.name': '', 'personal.email': 'email', 'personal.theme': '', 'personal.language': '', 'personal.timezone': '' } },
  { tab: 'sessions', options: { 'sec.currentPassword': '', 'step.title': '' } },
  { tab: 'tokens', options: { 'sec.tokenPermissions': '', 'sec.tokenExpires': 'tokenExpires' } },
];

/** On the general tab of every item, so they are searched once and not for each kind. */
export const EVERY_ITEM: Record<string, string> = { 'f.color': 'color', 'f.note': 'note' };

/** Fields that aren't options: they stand in a dialog, belong to something else that is listed, or filter what is shown. */
export const NOT_LISTED: string[] = [
  'step.confirm', 'step.firstCode', 'step.passkeyName', 'sec.tokenName', 'sec.newPassword', 'sec.repeatPassword', 'f.name', 'f.password', 'f.label',
  'f.previewGrade', 'rep.device', 'loc.search', 'trg.combine', 'trg.network', 'trg.device', 'ops.version', 'ops.typeUuid', 'kid.modeLabel',
  'kid.lasts', 'req.minutes', 'tabs.software', 'inst.searchIn', 'inst.search', 'dev.backgroundApps', 'files.newFolder', 'dev.logs.find', 'dev.logs.level',
  'dev.noRules', 'dev.onlyApps', 'dev.messageTitle', 'dev.messageBody', 'dev.wireguardConfig', 'cg.picture.title', 'cg.seed', 'cg.mute', 'dev.typeText',
  'n.from', 'n.to', 'n.service', 'n.minUrgency', 'n.enabled', 'n.household', 'rep.child', 'rep.children', 'rep.show',
  'req.addTo', 'links.find', 'sw.allDevices', 'sw.source', 'inst.file', 'f.packageName', 'inst.arguments', 'usb.which', 'f.username',
  'login.password', 'vol.label', 'f.os', 'f.policyKind', 'setup.time.carName', 'setup.device.games', 'f.whoUses', 'setup.done.remove',
];
