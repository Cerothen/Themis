import { Button } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { errorText } from '../api/errors';
import { useConfirm } from '../kit/KtConfirm';
import { useEditorLevel } from '../kit/KtEditorStack';

/** Takes the example child and device away again. */
export function RemoveExamples() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const confirm = useConfirm();
  const window = useEditorLevel();
  const go = useMutation({
    mutationFn: () => unwrap(api.DELETE('/api/v1/setup/examples')),
    onSuccess: () => { window?.close(); void qc.invalidateQueries(); notifications.show({ message: t('setup.removed'), color: 'green' }); },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const ask = async () => { if (await confirm({ title: t('setup.remove'), body: t('setup.removeBody'), confirmLabel: t('setup.remove'), danger: true })) go.mutate(); };
  return <Button size="compact-md" variant="light" color="red" loading={go.isPending} onClick={() => void ask()}>{t('setup.remove')}</Button>;
}
