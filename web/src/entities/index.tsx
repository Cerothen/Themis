import { useQuery } from '@tanstack/react-query';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { tk } from '../i18n';
import { KtAgentVersion } from '../kit/KtAgentVersion';
import { KtColorBadge } from '../kit/KtColorBadge';
import { KtTriggerBadge } from '../kit/KtTriggerBadge';
import { KtDeviceState, type DeviceState } from '../kit/KtDeviceState';
import { useFormat } from '../lib/format';
import { rules } from '../lib/validate';
import { defineEntity } from './define';
import type { Ent } from './rest';
import { ChildGeneral, ChoreForm, IdpClaim, UserForm, childPolicyLinks, deviceAssignment, devicePolicyLinks, deviceSoftware, useChildTabs, useDeviceTabs, useGroupTabs } from './forms/people';
import { BEHAVIORS, HolidayForm, OsField, holidayProblems, placeProblems, rowProblems, appProblems, sourceProblems, wifiProblems, useDomainTabs, useHardwareTabs, usePhoneTabs, usePlaceTabs, useScheduleTabs, useSoftwareTabs, useWifiTabs, windowProblems } from './forms/groups';
import { GameGeneral, useGameTabs, useEarningTabs, useGameGroupTabs } from './forms/learning';
import { gameHelp } from '../help/topics';
import { GameFooter } from '../pages/GamePlay';
import { DeviceFooter, useDeviceActions } from '../pages/DeviceWindow';
import { forChildren, forDevices } from '../pages/SendMessage';
import type { TFunction } from 'i18next';
import { downloadPolicy } from '../lib/download';
import { PolicyKind, hardwareCount, policyProblems, usePolicyTabs } from './forms/policy';

const Ago = ({ at }: { at: string }) => <>{useFormat().relative(at)}</>;
const str = (v: unknown) => (v === undefined || v === null ? '' : String(v));
const count = (key: string) => (r: Ent) => ((r[key] as unknown[] | null) ?? []).length;
type T = (k: string) => string;
const osCol = (t: T) => ({ key: 'os', title: t('f.os'), filter: 'select' as const, card: 'badge' as const, value: (r: Ent) => str(r.os) && t(`os.${r.os}`) });
const num = (key: string, title: string, card: 'kv' | false = 'kv') => ({ key, title, card, value: (r: Ent) => Number(r[key] ?? 0) });

const common = { viewPerm: 'policies.view', editPerm: 'policies.edit' };
const prim = { viewPerm: 'policies.view', editPerm: 'primitives.edit' };

export const child = defineEntity({
  kind: 'child', path: '/children', one: tk('e.child.one'), many: tk('e.child.many'), viewPerm: 'children.view', editPerm: 'children.edit',
  columns: (t) => [{ key: 'grade', title: t('f.grade'), filter: 'select', card: 'badge', value: (r) => str(r.grade) || '–' }],
  blank: () => ({ name: '', grade: '', arcade: [], avatarKind: 'symbol', avatarSymbol: '', reducedMotion: false, colorblindMode: false, highContrast: false }),
  useTabs: useChildTabs, General: ChildGeneral, generalFields: ['grade', 'birthYear', 'avatarKind', 'avatarSymbol'], related: [childPolicyLinks], together: forChildren,
});

/** What the dashboard knows about each device, renewed with every event of a device. */
export function useDeviceStates() {
  const live = useQuery({ queryKey: ['live'], queryFn: () => unwrap(api.GET('/api/v1/live')), refetchInterval: 60_000 }).data;
  return useMemo(() => {
    const by = new Map(live?.devices?.map((d) => [d.id, d.state]));
    return (r: Ent): Ent => ({ ...r, state: by.get(r.id) });
  }, [live]);
}

export const device = defineEntity({
  kind: 'device', path: '/devices', useMore: useDeviceStates, one: tk('e.device.one'), many: tk('e.device.many'), viewPerm: 'devices.view', editPerm: 'devices.edit', noCreate: true, noDelete: true,
  columns: (t) => [{ key: 'state', title: t('f.deviceState'), card: 'badge', filter: 'select', value: (r) => str(r.state) && t(`devState.${r.state}`), render: (r) => (r.state ? <KtDeviceState state={r.state as DeviceState} /> : null) }, osCol(t), { key: 'model', title: t('f.model'), card: 'kv', filter: 'text', value: (r) => `${str(r.manufacturer)} ${str(r.model)}`.trim() }, { key: 'agentVersion', title: t('f.agentVersion'), card: 'kv', filter: 'text', value: (r) => str(r.agentVersion), render: (r) => <KtAgentVersion os={str(r.os)} version={str(r.agentVersion)} /> }, { key: 'lastSeenAt', title: t('f.lastSeen'), card: 'kv', value: (r) => str(r.lastSeenAt), render: (r) => <Ago at={str(r.lastSeenAt)} /> }],
  blank: () => ({ name: '' }), useTabs: useDeviceTabs, Footer: DeviceFooter, useRowActions: useDeviceActions, together: forDevices, related: [deviceAssignment, devicePolicyLinks, deviceSoftware],
  serverKeys: ['os', 'parentId', 'model', 'manufacturer', 'osVersion', 'sdk', 'agentVersion', 'controlTier', 'timezone', 'battery', 'phoneNumber', 'enrolledAt', 'lastSeenAt'],
});

export const chore = defineEntity({
  kind: 'chore', path: '/chores', one: tk('e.chore.one'), many: tk('e.chore.many'), viewPerm: 'children.view', editPerm: 'chores.manage',
  columns: (t) => [num('rewardSeconds', t('f.rewardSeconds')), { key: 'kind', title: t('f.choreKind'), card: 'badge', filter: 'select', value: (r) => t(r.kind === 'once' ? 'f.once' : 'f.repeat') }],
  blank: () => ({ name: '', rewardSeconds: 900, days: 127, kind: 'repeat', children: [] }), Form: ChoreForm,
});

export const policy = defineEntity({
  kind: 'policy', path: '/policies', one: tk('e.policy.one'), many: tk('e.policy.many'), ...common, editPerm: 'policies.edit',
  columns: (t) => [
    { key: 'kind', title: t('f.policyKind'), filter: 'select', card: 'badge', value: (r) => t(r.kind === 'device' ? 'f.devicePolicy' : 'f.childPolicy') },
    osCol(t),
    { key: 'isDefault', title: t('f.default'), card: false, value: (r) => (r.isDefault ? t('f.default') : ''), render: (r) => (r.isDefault ? <KtColorBadge>{t('f.default')}</KtColorBadge> : null) },
    { key: 'triggers', title: t('trg.applies'), card: 'badge', filter: 'select', value: (r) => t(r.triggers ? 'trg.only' : 'trg.always'), render: (r) => (r.triggers ? <KtTriggerBadge /> : null) },
    { key: 'settings', title: t('f.settingsSet'), card: 'kv', value: (r) => Object.keys((r.settings as object | null) ?? {}).length },
  ],
  blank: () => ({ name: '', kind: 'child', settings: {}, items: [] }), useTabs: usePolicyTabs, check: policyProblems, General: PolicyKind, generalFields: ['kind', 'os'], keep: (r) => !!r.isDefault, serverKeys: ['isDefault'],
  useRowActions: () => {
    const { t } = useTranslation();
    return [{ label: t('pol.export'), onClick: (r) => downloadPolicy(r.id) }];
  },
});

export const softwareGroup = defineEntity({
  kind: 'software-group', path: '/software-groups', one: tk('e.software.one'), many: tk('e.software.many'), ...prim,
  columns: (t) => [osCol(t), num('packages', t('f.apps'))].map((c) => (c.key === 'packages' ? { ...c, value: count('packages') } : c)),
  blank: () => ({ name: '', os: 'android', packages: [] }), useTabs: useSoftwareTabs, General: OsField, generalFields: ['os'], check: appProblems, sorted: { packages: 'packageName' },
});
export const hardwareGroup = defineEntity({
  kind: 'hardware-group', path: '/hardware-groups', one: tk('e.hardware.one'), many: tk('e.hardware.many'), ...prim,
  columns: (t) => [osCol(t), { key: 'features', title: t('f.features'), card: 'kv', value: (r) => hardwareCount(t as TFunction, r.features).join(', ') }],
  blank: () => ({ name: '', os: 'android', features: [] }), useTabs: useHardwareTabs, General: OsField, generalFields: ['os'],
});
export const wifiGroup = defineEntity({
  kind: 'wifi-group', path: '/wifi-groups', one: tk('e.wifi.one'), many: tk('e.wifi.many'), ...prim,
  columns: (t) => [{ key: 'networks', title: t('f.networks'), card: 'kv', value: count('networks') }],
  blank: () => ({ name: '', networks: [] }), useTabs: useWifiTabs, check: wifiProblems,
});
export const schedule = defineEntity({
  kind: 'schedule', path: '/schedules', one: tk('e.schedule.one'), many: tk('e.schedule.many'), ...prim,
  columns: (t) => [{ key: 'windows', title: t('f.windows'), card: 'kv', value: count('windows') }],
  blank: () => ({ name: '', windows: [], holidays: [] }), useTabs: useScheduleTabs, check: windowProblems,
});
export const holiday = defineEntity({
  kind: 'holiday', path: '/holidays', one: tk('e.holiday.one'), many: tk('e.holiday.many'), ...prim,
  columns: (t) => [{ key: 'startDate', title: t('f.startDate'), card: 'kv', value: (r) => str(r.startDate) }, { key: 'endDate', title: t('f.endDate'), card: 'kv', value: (r) => str(r.endDate) }, { key: 'behavior', title: t('f.behavior'), card: 'badge', filter: 'select', value: (r) => t(BEHAVIORS.find((b) => b.id === r.behavior)?.label ?? 'f.noAccess') }],
  blank: () => ({ name: '', startDate: '', endDate: '', behavior: 'no_access', weekday: 0 }), Form: HolidayForm, check: holidayProblems,
});
export const domainGroup = defineEntity({
  kind: 'domain-group', path: '/domain-groups', one: tk('e.domain.one'), many: tk('e.domain.many'), ...prim,
  columns: (t) => [{ key: 'domains', title: t('f.domains'), card: 'kv', value: count('domains') }, { key: 'sourceUrl', title: t('f.sourceUrl'), card: false, value: (r) => str(r.sourceUrl) }],
  blank: () => ({ name: '', sourceUrl: '', sourceFormat: 'hosts', refreshHours: 24, domains: [] }), useTabs: useDomainTabs, check: sourceProblems, sorted: { domains: 'domain' }, serverKeys: ['lastRefreshedAt', 'lastError'],
});
export const phoneGroup = defineEntity({
  kind: 'phone-group', path: '/phone-groups', one: tk('e.phone.one'), many: tk('e.phone.many'), ...prim,
  columns: (t) => [{ key: 'numbers', title: t('f.numbers'), card: 'kv', value: count('numbers') }],
  blank: () => ({ name: '', numbers: [] }), useTabs: usePhoneTabs, check: rowProblems('numbers', 'number', rules.phone), sorted: { numbers: 'label' },
});
export const place = defineEntity({
  kind: 'place', path: '/places', one: tk('e.place.one'), many: tk('e.place.many'), ...prim,
  columns: (t) => [{ key: 'address', title: t('f.address'), card: 'kv', filter: 'text', value: (r) => str(r.address) }, num('radiusM', t('f.radiusM'))],
  blank: () => ({ name: '', address: '', radiusM: 200 }), useTabs: usePlaceTabs, check: placeProblems,
});

export const game = defineEntity({
  kind: 'game', path: '/games', help: (d) => gameHelp(d.key), one: tk('e.game.one'), many: tk('e.game.many'), viewPerm: 'policies.view', editPerm: 'learning.edit', noCreate: true, noDelete: true,
  columns: (t) => [{ key: 'category', title: t('f.category'), filter: 'select', card: 'badge', value: (r) => t(`game.${r.category}`) }, { key: 'freeSkips', title: t('f.freeSkips'), filter: 'select', card: 'kv', value: (r) => t(r.freeSkips ? 'dev.yes' : 'dev.no') }],
  blank: () => ({ name: '' }), useTabs: useGameTabs, General: GameGeneral, Footer: GameFooter, serverKeys: ['type', 'key', 'category', 'gradeMin', 'gradeMax', 'arcade', 'settingsSchema'],
});
export const gameGroup = defineEntity({
  kind: 'game-group', path: '/game-groups', one: tk('e.gameGroup.one'), many: tk('e.gameGroup.many'), viewPerm: 'policies.view', editPerm: 'learning.edit',
  columns: (t) => [{ key: 'games', title: t('f.games'), card: 'kv', value: count('games') }], blank: () => ({ name: '', autoAddArcade: false, autoAddEducation: false, games: [] }), useTabs: useGameGroupTabs,
});
export const earning = defineEntity({
  kind: 'earning', path: '/earnings', one: tk('e.earning.one'), many: tk('e.earning.many'), viewPerm: 'policies.view', editPerm: 'learning.edit',
  columns: (t) => [num('secondsPerCorrect', t('f.secondsPerCorrect')), num('maxMinutesPerWindow', t('f.maxMinutes')), { key: 'items', title: t('f.mix'), card: 'kv', value: count('items') }],
  blank: () => ({ name: '', secondsPerCorrect: 60, maxMinutesPerWindow: 30, skips: 3, skipWindowMinutes: 60, minSeconds: 3, bankable: true, arcadeToLearning: false, repeatPenaltyPct: 10, repeatForgetAfter: 15, items: [] }), useTabs: useEarningTabs,
});


export const user = defineEntity({
  kind: 'user', path: '/users', one: tk('e.user.one'), many: tk('e.user.many'), viewPerm: 'users.manage', editPerm: 'users.manage', noCreate: true,
  columns: (t) => [{ key: 'username', title: t('f.username'), filter: 'text', card: 'kv', value: (r) => str(r.username) }, { key: 'isAdmin', title: t('f.isAdmin'), card: 'badge', value: (r) => (r.isAdmin ? t('f.isAdmin') : '') }, { key: 'lastLoginAt', title: t('f.lastLogin'), card: false, value: (r) => str(r.lastLoginAt) }],
  blank: () => ({ name: '', groups: [] }), Form: UserForm, check: (d) => { const code = rules.email(str(d.email)); return code ? [{ path: 'email', code }] : []; }, serverKeys: ['username', 'lastLoginAt'],
});
export const group = defineEntity({
  kind: 'group', path: '/groups', one: tk('e.group.one'), many: tk('e.group.many'), viewPerm: 'users.manage', editPerm: 'users.manage',
  columns: (t) => [{ key: 'rules', title: t('f.permissions'), card: 'kv', value: count('rules') }, { key: 'children', title: t('nav.children'), card: 'kv', value: count('children') }, { key: 'devices', title: t('nav.devices'), card: 'kv', value: count('devices') }],
  blank: () => ({ name: '', idpClaim: '', rules: [], children: [], devices: [] }), useTabs: useGroupTabs, General: IdpClaim, generalFields: ['idpClaim'], sorted: { rules: 'permission' },
});
