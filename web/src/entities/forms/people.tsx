import { Button, Checkbox, Group, SegmentedControl, Select, SimpleGrid, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../../api/client';
import { usePermissions } from '../../api/hooks';
import { tk } from '../../i18n';
import { useConfirm } from '../../kit/KtConfirm';
import { KtFieldset } from '../../kit/KtFieldset';
import { useFormat } from '../../lib/format';
import { DeviceFiles } from '../../pages/DeviceFiles';
import type { FormProps, Related } from '../define';
import { useOptions } from '../rest';
import { LinkRows, RowList, useBind, type Row } from './ui';

const policyLinks = (path: string): Related => ({
  key: 'policyIds',
  url: (id) => `${path}/${id}/policies`,
  fromServer: (b) => (b.policyIds as string[] | null) ?? [],
  toServer: (v) => ({ policyIds: v }),
  empty: [],
});
export const childPolicyLinks = policyLinks('/children');
export const devicePolicyLinks = policyLinks('/devices');

export const deviceAssignment: Related = {
  key: 'assignment',
  url: (id) => `/devices/${id}/assignment`,
  fromServer: (b) => ({ loginMode: b.loginMode, defaultChildId: b.defaultChildId, childIds: b.childIds ?? [] }),
  toServer: (v) => v,
  empty: { loginMode: 'default_child', childIds: [] },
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
    onError: () => notifications.show({ message: t('errors.unknown'), color: 'red' }),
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

export function ChildForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const games = useOptions('/games');
  const groups = useOptions('/game-groups');
  const earnings = useOptions('/earnings');
  const grades = ['', 'JK', 'SK', '1', '2', '3', '4', '5', '6', '7', '8'].map((g) => ({ value: g, label: g || t('f.noGrade') }));
  const arcade = (p.d.arcade as Row[] | null) ?? [];
  const combined = [...games.map((o) => ({ ...o, value: 'g:' + o.value })), ...groups.map((o) => ({ ...o, value: 'gg:' + o.value }))];
  const rows = arcade.map((a) => ({ ref: a.gameId ? 'g:' + a.gameId : 'gg:' + a.gameGroupId }));
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {b.pick('grade', t('f.grade'), grades)}
        {b.num('birthYear', t('f.birthYear'), { min: 2000, max: 2100 })}
        {b.text('avatarSymbol', t('f.avatarSymbol'))}
        {b.pick('earningOverrideId', t('f.earningOverride'), earnings, { clearable: true })}
      </SimpleGrid>
      <KtFieldset legend={t('f.accessibility')}>
        <Stack gap="xs">
          {b.bool('reducedMotion', t('f.reducedMotion'))}
          {b.bool('colorblindMode', t('f.colorblind'))}
          {b.bool('highContrast', t('f.highContrast'))}
        </Stack>
      </KtFieldset>
      <PolicyLinks p={p} kind="child" />
      <KtFieldset legend={t('f.freeTimeGames')}>
        <LinkRows
          ro={p.ro}
          field="ref"
          options={combined}
          rows={rows}
          onChange={(r) => p.set('arcade', r.map((x) => (String(x.ref).startsWith('gg:') ? { gameGroupId: String(x.ref).slice(3) } : { gameId: String(x.ref).slice(2) })))}
        />
      </KtFieldset>
      {p.id && !p.ro && <ChildData id={p.id} />}
    </Stack>
  );
}

export function DeviceForm(p: FormProps) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const children = useOptions('/children');
  const a = (p.d.assignment as { loginMode: string; defaultChildId?: string; childIds: string[] }) ?? { loginMode: 'default_child', childIds: [] };
  const setA = (k: string, v: unknown) => p.set('assignment', { ...a, [k]: v });
  const b = useBind({ ...p, d: a as unknown as Record<string, unknown>, set: setA });
  const info: [string, string][] = [
    [t('f.os'), `${p.d.os} ${p.d.osVersion ?? ''}`], [t('f.model'), `${p.d.manufacturer ?? ''} ${p.d.model ?? ''}`], [t('f.agentVersion'), String(p.d.agentVersion ?? '')],
    [t('f.controlTier'), String(p.d.controlTier ?? '')], [t('f.enrolled'), fmt.dateTime(p.d.enrolledAt as string)], [t('f.lastSeen'), fmt.relative(p.d.lastSeenAt as string)],
  ];
  return (
    <Stack>
      <SimpleGrid cols={{ base: 1, sm: 2 }} spacing="xs">
        {info.map(([k, v]) => (
          <Group key={k} gap={6}><Text size="sm" c="dimmed">{k}:</Text><Text size="sm">{v}</Text></Group>
        ))}
      </SimpleGrid>
      <KtFieldset legend={t('f.whoUses')}>
        <Stack>
          {b.pick('loginMode', t('f.loginMode'), [{ value: 'default_child', label: t('f.defaultChild') }, { value: 'ask', label: t('f.askWhoIsUsing') }])}
          {a.loginMode === 'default_child' && b.pick('defaultChildId', t('f.defaultChildLabel'), children, { clearable: true })}
          <LinkRows ro={p.ro} field="childId" options={children} rows={a.childIds.map((x) => ({ childId: x }))} onChange={(r) => setA('childIds', r.map((x) => String(x.childId)))} />
        </Stack>
      </KtFieldset>
      <PolicyLinks p={p} kind="device" os={String(p.d.os ?? '')} />
      {p.id && <DeviceFiles id={p.id} />}
    </Stack>
  );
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
        {b.pick('kind', t('f.choreKind'), [{ value: 'repeat', label: t('f.repeat') }, { value: 'once', label: t('f.once') }])}
      </SimpleGrid>
      <KtFieldset legend={t('f.days')}>
        <Group gap="md">
          {names.map((n, i) => (
            <Checkbox key={n} label={t(`day.${n}`)} disabled={p.ro} checked={!!(days & (1 << i))} onChange={(e) => p.set('days', e.currentTarget.checked ? days | (1 << i) : days & ~(1 << i))} />
          ))}
        </Group>
      </KtFieldset>
      <KtFieldset legend={t('f.forChildren')}>
        <LinkRows ro={p.ro} field="childId" options={children} rows={links} onChange={(r) => p.set('children', r.map((x) => ({ childId: x.childId })))} />
      </KtFieldset>
    </Stack>
  );
}

export { RowList };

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
      <KtFieldset legend={t('f.permissionGroups')}>
        <Text size="xs" c="dimmed">{t('f.permissionGroupsHint')}</Text>
        <LinkRows ro={p.ro} field="groupId" kind="group" options={groups} rows={(p.d.groups as Row[] | null) ?? []} onChange={(r) => p.set('groups', r.map((x) => ({ groupId: x.groupId })))} />
      </KtFieldset>
    </Stack>
  );
}

export function GroupForm(p: FormProps) {
  const { t } = useTranslation();
  const b = useBind(p);
  const perms = usePermissions().data ?? [];
  const children = useOptions('/children');
  const rules = (p.d.rules as Row[] | null) ?? [];
  return (
    <Stack>
      {b.text('idpClaim', t('f.idpClaim'))}
      <KtFieldset legend={t('f.rules')}>
        <Text size="xs" c="dimmed">{t('f.rulesHint')}</Text>
        <RowList ro={p.ro} rows={rules} onChange={(r) => p.set('rules', r)} addLabel={t('f.addRule')} blank={() => ({ permission: perms[0]?.id ?? '', effect: 'allow' })}
          render={(r, set) => (
            <>
              <Select label={t('f.permission')} searchable data={perms.map((x) => ({ value: x.id, label: x.name, group: x.group }))} value={String(r.permission ?? '')} onChange={(v) => v && set('permission', v)} disabled={p.ro} style={{ flex: 1 }} allowDeselect={false} />
              <SegmentedControl size="xs" disabled={p.ro} value={String(r.effect)} onChange={(v) => set('effect', v)} data={[{ value: 'allow', label: t('f.allow') }, { value: 'deny', label: t('f.deny') }]} />
            </>
          )} />
      </KtFieldset>
      <KtFieldset legend={t('f.visibleChildren')}>
        <Text size="xs" c="dimmed">{t('f.visibleChildrenHint')}</Text>
        <LinkRows ro={p.ro} field="childId" options={children} rows={(p.d.children as Row[] | null) ?? []} onChange={(r) => p.set('children', r.map((x) => ({ childId: x.childId })))} />
      </KtFieldset>
    </Stack>
  );
}
