import { Button, Modal, MultiSelect, PasswordInput, Stack, Switch, TextInput, Group } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQueryClient } from '@tanstack/react-query';
import { IconPlus } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { errorText } from '../api/errors';
import { rest, useOptions } from '../entities/rest';
import { info, HelpTitle, HelpTopic } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { KtTextInput } from '../kit/KtInput';
import { needed, rules } from '../lib/validate';
import { MIN_PASSWORD } from '../lib/password';
import * as E from '../entities';
import { KtFieldset } from '../kit/KtFieldset';
import { useMe } from '../api/hooks';

function NewUser() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const blank = { username: '', name: '', email: '', password: '', isAdmin: false, groups: [] as string[] };
  const [u, setU] = useState(blank);
  const groups = useOptions('/groups');
  const go = async () => {
    try {
      await rest('POST', '/api/v1/users/builtin', u);
      void qc.invalidateQueries({ queryKey: ['/users'] });
      setOpen(false);
      setU(blank);
    } catch (e) {
      notifications.show({ message: errorText(e), color: 'red' });
    }
  };
  return (
    <>
      <Button leftSection={<IconPlus size={16} />} onClick={() => setOpen(true)}>{t('f.newUser')}</Button>
      <Modal opened={open} onClose={() => setOpen(false)} title={<HelpTitle to={WINDOW_HELP.newUser}>{t('f.newUser')}</HelpTitle>}>
        <HelpTopic value={WINDOW_HELP.newUser}><Stack>
          <KtTextInput rule={rules.username} {...info('username', t('f.username'))} value={u.username} onChange={(e) => setU({ ...u, username: e.currentTarget.value })} required />
          <TextInput label={t('f.name')} value={u.name} onChange={(e) => setU({ ...u, name: e.currentTarget.value })} />
          <KtTextInput rule={rules.email} {...info('email', t('f.email'))} value={u.email} onChange={(e) => setU({ ...u, email: e.currentTarget.value })} />
          <PasswordInput label={t('login.password')} description={t('sec.resetHint', { n: MIN_PASSWORD })} autoComplete="new-password" value={u.password} onChange={(e) => setU({ ...u, password: e.currentTarget.value })} required />
          <Switch {...info('isAdmin', t('f.isAdmin'))} checked={u.isAdmin} onChange={(e) => setU({ ...u, isAdmin: e.currentTarget.checked })} />
          {!u.isAdmin && <MultiSelect label={t('f.permissionGroups')} data={groups} value={u.groups} onChange={(v) => setU({ ...u, groups: v })} />}
          <Group justify="flex-end"><Button variant="default" onClick={() => setOpen(false)}>{t('common.cancel')}</Button><Button disabled={!!needed(rules.username)(u.username) || !!rules.email(u.email) || u.password.length < MIN_PASSWORD} onClick={() => void go()}>{t('common.save')}</Button></Group>
        </Stack></HelpTopic>
      </Modal>
    </>
  );
}

/** Settings > Users and groups. */
export function UsersTab() {
  const { t } = useTranslation();
  const me = useMe().data;
  return (
    <Stack>
      <KtFieldset legend={t('e.user.many')}>
        <E.user.Tab extra={me?.isAdmin || me?.permissions?.includes('users.manage') ? <NewUser /> : undefined} />
      </KtFieldset>
      <KtFieldset legend={t('f.permissionGroups')}>
        <E.group.Tab />
      </KtFieldset>
    </Stack>
  );
}
