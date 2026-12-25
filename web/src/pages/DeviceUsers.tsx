import { Alert, Badge, Button, Group, Paper, Select, SimpleGrid, Stack, Switch, Text } from '@mantine/core';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { Schemas } from '../api/client';
import { useCan } from '../api/hooks';
import { useOptions } from '../entities/rest';
import { info } from '../help/help';
import { KtTextInput } from '../kit/KtInput';
import { rules } from '../lib/validate';
import { useConfirm } from '../kit/KtConfirm';
import { KtFieldset } from '../kit/KtFieldset';
import { useSend } from './DeviceWindow';

export type DeviceUser = Schemas['DeviceUser'];

/**
 * The user accounts of a device: who uses each by default, and the only apps allowed in it. The
 * main account's child is the device's own, set above. On a computer, accounts can also be left
 * without rules.
 */
export function DeviceUsers({ id, os, users, ro, onChange }: { id?: string; os: string; users: DeviceUser[]; ro?: boolean; onChange: (users: DeviceUser[]) => void }) {
  const { t } = useTranslation();
  const can = useCan();
  const confirm = useConfirm();
  const send = useSend(id ?? '');
  const children = useOptions('/children');
  const lists = useOptions('/software-groups', undefined, { os });
  const [name, setName] = useState('');
  const pc = os !== 'android';
  const set = (u: DeviceUser, patch: Partial<DeviceUser>) => onChange(users.map((x) => (x.key === u.key ? { ...x, ...patch } : x)));
  const title = (u: DeviceUser) => (u.kind === 'main' ? t('dev.mainUser') : u.name || t('dev.userNo', { n: u.key }));
  return (
    <KtFieldset legend={t('dev.users')}>
      <Stack gap="xs">
        <Text size="xs" c="dimmed">{t(pc ? 'dev.usersHintPc' : 'dev.usersHint')}</Text>
        {!ro && id && can('devices.enroll') && (
          <Group align="flex-start" className="kt-row">
            <KtTextInput rule={pc ? rules.windowsUser : rules.any} label={t('dev.newUser')} description={pc ? t('dev.newUserPcHint') : undefined} value={name} maxLength={60} onChange={(e) => setName(e.currentTarget.value)} style={{ flex: 1 }} />
            <Button variant="light" disabled={!name.trim() || (pc && !!rules.windowsUser(name))} loading={send.isPending} onClick={() => send.mutate({ kind: 'create_user', payload: { name: name.trim() } }, { onSuccess: () => setName('') })}>{t('dev.addUser')}</Button>
          </Group>
        )}
        {users.map((u) => (
          <Paper key={u.key} withBorder p="sm" data-testid={`user-${u.key}`}>
            <Group justify="space-between" mb="xs">
              <Group gap="xs">
                <Text fw={600}>{title(u)}</Text>
                {!u.managed && <Badge color="orange" variant="light">{t('dev.userNotManaged')}</Badge>}
                {u.kind === 'admin' && <Badge color="orange" variant="light">{t('dev.adminUser')}</Badge>}
                {!pc && u.managed && u.kind !== 'main' && !u.deviceId && <Badge color="gray" variant="light">{t('dev.userNotStarted')}</Badge>}
              </Group>
              <Group gap="xs">
              {!pc && u.managed && (u.kind === 'main' || u.deviceId) && users.length > 1 && id && can('devices.command', id) && (
                <Button size="compact-sm" variant="subtle" onClick={() => send.mutate({ kind: 'switch_user', payload: u.kind === 'main' ? {} : { key: u.key } })}>{t('dev.switchTo')}</Button>
              )}
              {u.kind !== 'main' && u.kind !== 'admin' && !ro && can('devices.remove', id) && (
                <Button size="compact-sm" variant="subtle" color="red" onClick={async () => { if (await confirm({ title: t('dev.removeUser'), body: t('dev.removeUserBody', { name: title(u) }), confirmLabel: t('dev.removeUser'), danger: true })) send.mutate({ kind: 'remove_user', payload: { key: u.key } }); }}>
                  {t('dev.removeUser')}
                </Button>
              )}
              </Group>
            </Group>
            {pc && <Switch mb="xs" label={t('dev.noRules')} description={t('dev.noRulesHint')} checked={!!u.exempt} disabled={ro} onChange={(e) => set(u, { exempt: e.currentTarget.checked })} />}
            {u.kind === 'admin' && !u.exempt && <Alert color="orange" mb="xs">{t('dev.adminUserHint')}</Alert>}
            {u.exempt ? null : u.managed ? (
              <SimpleGrid cols={{ base: 1, sm: 2 }}>
                {u.kind !== 'main' && <Select label={t('f.defaultChildLabel')} placeholder={t('dev.sameAsDevice')} data={children} value={u.childId ?? null} onChange={(v) => set(u, { childId: v ?? undefined })} disabled={ro} clearable searchable />}
                <Select {...info('onlyApps', t('dev.onlyApps'))} placeholder={t('dev.onlyAppsNone')} data={lists} value={u.softwareGroupId ?? null} onChange={(v) => set(u, { softwareGroupId: v ?? undefined })} disabled={ro} clearable searchable />
              </SimpleGrid>
            ) : <Text size="xs" c="dimmed">{t('dev.userNotManagedHint')}</Text>}
          </Paper>
        ))}
        {users.some((u) => u.softwareGroupId) && <Text size="xs" c="dimmed">{t('dev.onlyAppsHint')}</Text>}
      </Stack>
    </KtFieldset>
  );
}

/** Which user is on the screen of a device with several; everything sent to it goes there by itself. */
export function ActiveUser({ id, active }: { id: string; active?: Schemas['DevicesAccountInUse'] }) {
  const { t } = useTranslation();
  const can = useCan();
  const send = useSend(id);
  if (!active) return null;
  return (
    <Alert color="blue" mb="md" data-testid="active-user">
      <Group justify="space-between">
        <Text size="sm">{active.main ? t('dev.activeMain') : t('dev.activeUser', { name: active.name })}</Text>
        {!active.main && can('devices.command', id) && <Button size="compact-sm" variant="light" loading={send.isPending} onClick={() => send.mutate({ kind: 'switch_user' })}>{t('dev.switchMain')}</Button>}
      </Group>
    </Alert>
  );
}

/** Shown instead of the rules of a user account that is listed as a device of its own. */
export function AccountOfDevice() {
  const { t } = useTranslation();
  return <Alert color="blue">{t('dev.isAccount')}</Alert>;
}
