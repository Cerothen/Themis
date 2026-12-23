import { Button, Group, PasswordInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../../api/client';
import { errorText } from '../../api/errors';
import { KtFieldset } from '../../kit/KtFieldset';
import { MIN_PASSWORD } from '../../lib/password';

/** Gives another person a new password; saved at once, apart from the rest of the form. */
export function ResetPassword({ id }: { id: string }) {
  const { t } = useTranslation();
  const [password, setPassword] = useState('');
  const save = useMutation({
    mutationFn: () => unwrap(api.PUT('/api/v1/users/{id}/password', { params: { path: { id } }, body: { password } })),
    onSuccess: () => {
      setPassword('');
      notifications.show({ message: t('sec.resetDone'), color: 'green' });
    },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  return (
    <KtFieldset legend={t('sec.resetPassword')}>
      <Group align="flex-start" className="kt-row">
        <PasswordInput label={t('sec.newPassword')} description={t('sec.resetHint', { n: MIN_PASSWORD })} value={password} onChange={(e) => setPassword(e.currentTarget.value)} autoComplete="new-password" style={{ flex: 1 }} />
        <Button variant="light" disabled={password.length < MIN_PASSWORD} loading={save.isPending} onClick={() => save.mutate()}>{t('sec.resetPassword')}</Button>
      </Group>
    </KtFieldset>
  );
}
