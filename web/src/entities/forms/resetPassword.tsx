import { Button, Group, PasswordInput, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../../api/client';
import { errorText } from '../../api/errors';
import { useConfirm } from '../../kit/KtConfirm';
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

/** Takes away the second step of somebody who lost their phone and the recovery codes. */
export function ResetSecondStep({ id }: { id: string }) {
  const { t } = useTranslation();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const [done, setDone] = useState(false);
  const go = useMutation({
    mutationFn: () => unwrap(api.DELETE('/api/v1/users/{id}/second-step', { params: { path: { id } } })),
    onSuccess: () => {
      setDone(true);
      void qc.invalidateQueries({ queryKey: ['/users'] });
      notifications.show({ message: t('step.resetDone'), color: 'green' });
    },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  if (done) return null;
  return (
    <KtFieldset legend={t('step.title')}>
      <Group justify="space-between" className="kt-row">
        <Text size="sm">{t('step.resetHint')}</Text>
        <Button variant="light" color="red" loading={go.isPending} onClick={async () => { if (await confirm({ title: t('step.resetTitle'), body: t('step.resetBody'), confirmLabel: t('step.reset'), danger: true })) go.mutate(); }}>{t('step.reset')}</Button>
      </Group>
    </KtFieldset>
  );
}
