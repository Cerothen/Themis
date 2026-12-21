import { Button, Modal, PasswordInput, Stack, Switch, TextInput, Group } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQueryClient } from '@tanstack/react-query';
import { IconPlus } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { rest } from '../entities/rest';
import * as E from '../entities';
import { KtFieldset } from '../kit/KtFieldset';
import { useMe } from '../api/hooks';

function NewUser() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const [u, setU] = useState({ username: '', name: '', email: '', password: '', isAdmin: false });
  const go = async () => {
    try {
      await rest('POST', '/api/v1/users/builtin', u);
      void qc.invalidateQueries({ queryKey: ['/users'] });
      setOpen(false);
      setU({ username: '', name: '', email: '', password: '', isAdmin: false });
    } catch {
      notifications.show({ message: t('errors.unknown'), color: 'red' });
    }
  };
  return (
    <>
      <Button leftSection={<IconPlus size={16} />} onClick={() => setOpen(true)}>{t('f.newUser')}</Button>
      <Modal opened={open} onClose={() => setOpen(false)} title={t('f.newUser')}>
        <Stack>
          <TextInput label={t('f.username')} value={u.username} onChange={(e) => setU({ ...u, username: e.currentTarget.value })} required />
          <TextInput label={t('f.name')} value={u.name} onChange={(e) => setU({ ...u, name: e.currentTarget.value })} />
          <TextInput label={t('f.email')} value={u.email} onChange={(e) => setU({ ...u, email: e.currentTarget.value })} />
          <PasswordInput label={t('login.password')} value={u.password} onChange={(e) => setU({ ...u, password: e.currentTarget.value })} required />
          <Switch label={t('f.isAdmin')} checked={u.isAdmin} onChange={(e) => setU({ ...u, isAdmin: e.currentTarget.checked })} />
          <Group justify="flex-end"><Button variant="default" onClick={() => setOpen(false)}>{t('common.cancel')}</Button><Button onClick={() => void go()}>{t('common.save')}</Button></Group>
        </Stack>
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
