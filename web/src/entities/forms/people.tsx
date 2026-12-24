import { Button, Checkbox, Group, Loader, SegmentedControl, Select, SimpleGrid, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation } from '@tanstack/react-query';
import { lazy, Suspense, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../../api/client';
import { useCan, usePermissions } from '../../api/hooks';
import { tk } from '../../i18n';
import { useConfirm } from '../../kit/KtConfirm';
import type { FormTab } from '../../kit/KtFormState';
import { KtFieldset } from '../../kit/KtFieldset';
import { info } from '../../help/help';
import { ChildAvatar, ChildSignIn, ChildTempWindows, ChildTime } from '../../pages/ChildWindow';
import { DeviceFiles } from '../../pages/DeviceFiles';
import { DeviceAppsPanel } from '../../pages/DeviceApps';
import { DeviceLogsPanel } from '../../pages/DeviceLogs';
import { AccountOfDevice, ActiveUser, DeviceUsers, type DeviceUser } from '../../pages/DeviceUsers';
import { ConnectFirst, DeviceActionsPanel, DeviceNetworkPanel, DeviceScreenPanel, DeviceStatusPanel, useDeviceStatus } from '../../pages/DeviceWindow';
import type { FormProps, Related } from '../define';
import { useOptions } from '../rest';
import { errorText } from '../../api/errors';
import { permissionOptions, useRegistryText } from '../../lib/registryText';
import { ResetPassword } from './resetPassword';
import { LinkRows, PickLink, RowList, useBind, type Row } from './ui';
import { useGameRefs } from './learning';

/** The terminal is big and rarely needed, so it is only loaded when it is opened. */
const DeviceTerminal = lazy(() => import('../../pages/DeviceTerminal'));

const policyLinks = (path: string): Related => ({
  key: 'policyIds',
  url: (id) => `${path}/${id}/policies`,
  fromServer: (b) => (b.policyIds as string[] | null) ?? [],
  toServer: (v) => ({ policyIds: v }),
  empty: [],
});
export const childPolicyLinks = policyLinks('/children');
export const devicePolicyLinks = policyLinks('/devices');

export const deviceSoftware: Related = {
  key: 'softwareGroupIds',
  url: (id) => `/devices/${id}/software-groups`,
  fromServer: (b) => (b.softwareGroupIds as string[] | null) ?? [],
  toServer: (v) => ({ softwareGroupIds: v }),
  empty: [],
};

/** The software groups whose apps the device installs by itself. */
function SoftwareLinks({ p }: { p: FormProps }) {
  const { t } = useTranslation();
  const can = useCan();
  const os = String(p.d.os ?? '');
  const opts = useOptions('/software-groups', (e) => e.os === os);
  const ids = (p.d.softwareGroupIds as string[]) ?? [];
  return (
    <KtFieldset legend={t('sw.keep')}>
      <Text size="xs" c="dimmed">{t('sw.keepHint')}</Text>
      <LinkRows sorted ro={p.ro || !can('devices.install')} field="softwareGroupId" kind="software-group" initial={{ os }} options={opts} rows={ids.map((x) => ({ softwareGroupId: x }))} onChange={(r) => p.set('softwareGroupIds', r.map((x) => String(x.softwareGroupId)))} />
    </KtFieldset>
  );
}

type Assignment = { loginMode: string; defaultChildId?: string; childIds: string[]; users: DeviceUser[] };

export const deviceAssignment: Related = {
  key: 'assignment',
  url: (id) => `/devices/${id}/assignment`,
  fromServer: (b) => ({ loginMode: b.loginMode, defaultChildId: b.defaultChildId, childIds: b.childIds ?? [], users: b.users ?? [] }),
  toServer: (v) => ({ ...(v as Assignment), users: (v as Assignment).users.map(({ key, childId, exempt, softwareGroupId }) => ({ key, childId, exempt, softwareGroupId })) }),
  empty: { loginMode: 'default_child', childIds: [], users: [] },
};

/** Policies linked to a child or device, in order. Device editors only offer policies for the device's OS. */
function PolicyLinks({ p, kind, os }: { p: FormProps; kind: 'child' | 'device'; os?: string }) {
  const { t } = useTranslation();
  const opts = useOptions('/policies', (e) => !e.isDefault, { kind, ...(os ? { os } : {}) });
  const ids = (p.d.policyIds as string[]) ?? [];
  return (
    <KtFieldset legend={t(kind === 'child' ? tk('f.childPolicies') : tk('f.devicePolicies'))}>
      <Text size="xs" c="dimmed" mb="xs">{t(kind === 'child' ? tk('f.childPoliciesHint') : tk('f.devicePoliciesHint'))}</Text>
      <LinkRows ro={p.ro} field="policyId" kind="policy" options={opts} rows={ids.map((x) => ({ policyId: x }))} onChange={(r) => p.set('policyIds', r.map((x) => String(x.policyId)))} />
    </KtFieldset>
  );
}

/** Download or erase what has been collected about a child. */
function ChildData({ id }: { id: string }) {
  const { t } = useTranslation();
  const confirm = useConfirm();
  const erase = useMutation({
    mutationFn: () => unwrap(api.DELETE('/api/v1/children/{id}/data', { params: { path: { id } } })),
    onSuccess: () => notifications.show({ message: t('ops.dataDeleted'), color: 'green' }),
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  return (
    <KtFieldset legend={t('ops.collected')}>
      <Text size="xs" c="dimmed">{t('ops.collectedHint')}</Text>
      <Group>
        <Button variant="light" component="a" href={`/api/v1/children/${id}/export`}>{t('ops.exportData')}</Button>
        <Button variant="light" color="red" loading={erase.isPending} onClick={async () => { if (await confirm({ title: t('ops.deleteData'), body: t('ops.deleteDataBody'), confirmLabel: t('ops.deleteData'), danger: true })) erase.mutate(); }}>
          {t('ops.deleteData')}
        </Button>
      </Group>
    </KtFieldset>
  );
}

export function ChildGeneral(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const grades = ['', 'JK', 'SK', '1', '2', '3', '4', '5', '6', '7', '8'].map((g) => ({ value: g, label: g || t('f.noGrade') }));
  return (
    <>
      <ChildAvatar id={p.id} ro={p.ro} symbol={String(p.d.avatarSymbol ?? '')} picture={p.d.avatarKind === 'png'} onSymbol={(v) => p.set('avatarSymbol', v)} onPicture={(on) => p.set('avatarKind', on ? 'png' : 'symbol')} />
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {b.pick('grade', t('f.grade'), grades)}
        {b.num('birthYear', t('f.birthYear'), { min: 1990, max: 2100, optional: true })}
      </SimpleGrid>
    </>
  );
}

export function useChildTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  const b = useBind(p);
  const g = useGameRefs();
  const earnings = useOptions('/earnings');
  const arcade = (p.d.arcade as Row[] | null) ?? [];
  const id = p.id;
  return [
    ...(id ? [{ id: 'time', label: t('kid.tab.time'), content: () => <Stack><ChildTime id={id} /><ChildTempWindows id={id} /></Stack> }] : []),
    {
      id: 'rules', label: t('dev.tab.rules'), fields: ['policyIds', 'earningOverrideId'], content: () => (
        <Stack>
          <PolicyLinks p={p} kind="child" />
          <PickLink kind="earning" explain="earningOverride" label={t('f.earningOverride')} options={earnings} value={(p.d.earningOverrideId as string | null) ?? undefined} onChange={(v) => p.set('earningOverrideId', v)} clearable ro={p.ro} />
        </Stack>
      ),
    },
    {
      id: 'games', label: t('f.freeTimeGames'), fields: ['arcade'], content: () => (
        <LinkRows sorted ro={p.ro} field="ref" kind="game-group" kindOf={g.kindOf} made={g.made} options={g.options} rows={arcade.map((a) => ({ ref: g.ref(a) }))} onChange={(r) => p.set('arcade', r.map((x) => g.item(x.ref)))} />
      ),
    },
    {
      id: 'access', label: t('kid.tab.access'), fields: ['reducedMotion', 'colorblindMode', 'highContrast'], content: () => (
        <Stack>
          <KtFieldset legend={t('f.accessibility')}>
            <Stack gap="xs">
              {b.bool('reducedMotion', t('f.reducedMotion'))}
              {b.bool('colorblindMode', t('f.colorblind'))}
              {b.bool('highContrast', t('f.highContrast'))}
            </Stack>
          </KtFieldset>
          {id && !p.ro && <ChildSignIn id={id} />}
        </Stack>
      ),
    },
    ...(id && !p.ro ? [{ id: 'data', label: t('kid.tab.data'), content: () => <ChildData id={id} /> }] : []),
  ];
}

export function useDeviceTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  const status = useDeviceStatus(p.id);
  const can = useCan();
  const children = useOptions('/children');
  const a = (p.d.assignment as Assignment | undefined) ?? { loginMode: 'default_child', childIds: [], users: [] };
  const setA = (k: string, v: unknown) => p.set('assignment', { ...a, [k]: v });
  const b = useBind({ ...p, d: a as unknown as Record<string, unknown>, set: setA }, 'assignment.');
  const rules = p.d.parentId ? <AccountOfDevice /> : (
    <Stack>
      <KtFieldset legend={t('f.whoUses')}>
        <Stack>
          {b.pick('loginMode', t('f.loginMode'), [{ value: 'default_child', label: t('f.defaultChild') }, { value: 'ask', label: t('f.askWhoIsUsing') }])}
          {a.loginMode === 'default_child' && b.pick('defaultChildId', t('f.defaultChildLabel'), children, { clearable: true })}
          <Text size="xs" c="dimmed">{t('f.whoUsesHint')}</Text>
          <LinkRows sorted ro={p.ro} field="childId" kind="child" options={children} rows={a.childIds.map((x) => ({ childId: x }))} onChange={(r) => setA('childIds', r.map((x) => String(x.childId)))} />
        </Stack>
      </KtFieldset>
      {a.users.length > 0 && <DeviceUsers id={p.id ?? undefined} os={String(p.d.os ?? '')} users={a.users} ro={!!p.ro} onChange={(u) => setA('users', u)} />}
      <PolicyLinks p={p} kind="device" os={String(p.d.os ?? '')} />
    </Stack>
  );
  const id = p.id ?? '';
  const fields: Record<string, string[]> = { rules: ['assignment', 'policyIds'], apps: ['softwareGroupIds'] };
  // These hold a table, a picture or a terminal.
  const wide = ['screen', 'apps', 'files', 'terminal', 'logs'];
  // These show the user on the device's screen, and start again when that changes.
  const own = ['screen', 'apps', 'files', 'logs'];
  const active = status.data?.inUse;
  const who = active?.deviceId ?? id;
  const panels: [string, boolean, () => ReactNode][] = [
    ['status', true, () => <><ActiveUser id={id} active={active} /><DeviceStatusPanel id={id} /></>],
    ['rules', true, () => rules],
    ['actions', true, () => <DeviceActionsPanel id={id} name={String(p.d.name ?? '')} />],
    ['screen', can('devices.screen'), () => <DeviceScreenPanel key={who} id={id} />],
    ['apps', true, () => <DeviceAppsPanel key={who} id={id} os={String(p.d.os ?? '')} groups={!p.d.parentId && ['android', 'windows', 'ios'].includes(String(p.d.os)) && <SoftwareLinks p={p} />} />],
    ['files', can('devices.files'), () => <ConnectFirst key={who} hint={t('files.connectHint')}>{() => <DeviceFiles id={id} />}</ConnectFirst>],
    ['terminal', ['android', 'windows'].includes(String(p.d.os)) && can('devices.terminal'), () => <ConnectFirst hint={t('term.hint')}>{() => <Suspense fallback={<Loader size="sm" />}><DeviceTerminal id={id} /></Suspense>}</ConnectFirst>],
    ['network', true, () => <DeviceNetworkPanel id={id} />],
    ['logs', !!status.data?.debugBuild && can('devices.logs'), () => <ConnectFirst key={who} hint={t('dev.logs.connectHint')}>{() => <DeviceLogsPanel id={id} name={String(p.d.name ?? '')} />}</ConnectFirst>],
  ];
  return panels.filter(([, ok]) => ok).map(([k, , body]) => ({
    id: k, label: t(`dev.tab.${k}`), fields: fields[k], wide: wide.includes(k),
    content: () => <>{own.includes(k) && active && !active.main && <ActiveUser id={id} active={active} />}{body()}</>,
  }));
}

export function ChoreForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const children = useOptions('/children');
  const days = (p.d.days as number) ?? 0;
  const names = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'];
  const links = (p.d.children as Row[] | null) ?? [];
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {b.num('rewardSeconds', t('f.rewardSeconds'), { min: 15, max: 14400, step: 15 })}
        {b.pick('kind', t('f.choreKind'), [{ value: 'repeat', label: t('f.repeat') }, { value: 'once', label: t('f.once') }], { info: 'choreKind' })}
      </SimpleGrid>
      <KtFieldset legend={t('f.days')}>
        <Group gap="md">
          {names.map((n, i) => (
            <Checkbox key={n} label={t(`day.${n}`)} disabled={p.ro} checked={!!(days & (1 << i))} onChange={(e) => p.set('days', e.currentTarget.checked ? days | (1 << i) : days & ~(1 << i))} />
          ))}
        </Group>
      </KtFieldset>
      <KtFieldset legend={t('f.forChildren')}>
        <LinkRows sorted ro={p.ro} field="childId" kind="child" options={children} rows={links} onChange={(r) => p.set('children', r.map((x) => ({ childId: x.childId })))} />
      </KtFieldset>
    </Stack>
  );
}

export function UserForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const groups = useOptions('/groups');
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        <Text size="sm">{t('f.username')}: {String(p.d.username ?? '')}</Text>
        {b.text('email', t('f.email'))}
      </SimpleGrid>
      {b.bool('isAdmin', t('f.isAdmin'))}
      {b.bool('disabled', t('f.disabled'))}
      {p.id && !p.ro && !!p.d.username && <ResetPassword id={p.id} />}
      <KtFieldset legend={t('f.permissionGroups')}>
        <Text size="xs" c="dimmed">{t('f.permissionGroupsHint')}</Text>
        <LinkRows ro={p.ro} field="groupId" kind="group" options={groups} rows={(p.d.groups as Row[] | null) ?? []} onChange={(r) => p.set('groups', r.map((x) => ({ groupId: x.groupId })))} />
      </KtFieldset>
    </Stack>
  );
}

export function useGroupTabs(p: FormProps): FormTab[] {
  const { t } = useTranslation();
  const perms = usePermissions().data ?? [];
  const reg = useRegistryText();
  const children = useOptions('/children');
  const rules = (p.d.rules as Row[] | null) ?? [];
  return [
    {
      id: 'rules', label: t('f.rules'), fields: ['rules'], content: () => (
        <Stack gap="xs">
          <Text size="xs" c="dimmed">{t('f.rulesHint')}</Text>
          <RowList ro={p.ro} rows={rules} onChange={(r) => p.set('rules', r)} addLabel={t('f.addRule')} blank={() => ({ permission: perms.find((x) => !rules.some((r) => r.permission === x.id))?.id ?? '', effect: 'allow' })}
            render={(r, set) => (
              <>
                <Select {...info('permission', t('f.permission'))} searchable data={permissionOptions(perms, reg)} value={String(r.permission ?? '')} onChange={(v) => v && set('permission', v)} disabled={p.ro} style={{ flex: 1 }} allowDeselect={false} />
                <SegmentedControl size="xs" disabled={p.ro} value={String(r.effect)} onChange={(v) => set('effect', v)} data={[{ value: 'allow', label: t('f.allow') }, { value: 'deny', label: t('f.deny') }]} />
              </>
            )} />
        </Stack>
      ),
    },
    {
      id: 'children', label: t('f.visibleChildren'), fields: ['children'], content: () => (
        <Stack gap="xs">
          <Text size="xs" c="dimmed">{t('f.visibleChildrenHint')}</Text>
          <LinkRows sorted ro={p.ro} field="childId" kind="child" options={children} rows={(p.d.children as Row[] | null) ?? []} onChange={(r) => p.set('children', r.map((x) => ({ childId: x.childId })))} />
        </Stack>
      ),
    },
  ];
}

export function IdpClaim(p: FormProps) {
  const { t } = useTranslation();
  return useBind(p).text('idpClaim', t('f.idpClaim'));
}
