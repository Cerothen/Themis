import { Button, Group, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../../api/client';
import { errorText } from '../../api/errors';
import { useFormat } from '../../lib/format';
import type { FormProps } from '../define';

/** State of a saved group's self-updating list, with a fetch-now button. */
export function ListRefresh(p: FormProps) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const [done, setDone] = useState<{ domains: number; error?: string } | null>(null);
  const run = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/domain-groups/{id}/refresh', { params: { path: { id: p.id! } } })),
    onSuccess: setDone,
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const error = done ? done.error : String(p.d.lastError ?? '');
  const last = p.d.lastRefreshedAt as string | undefined;
  return (
    <Group justify="space-between">
      <Text size="xs" c={error ? 'red' : 'dimmed'}>
        {error || (done ? t('f.fromSource', { count: done.domains }) : last ? t('f.lastRefreshed', { when: fmt.dateTime(last) }) : t('f.notRefreshed'))}
      </Text>
      {!p.ro && <Button size="compact-sm" variant="light" loading={run.isPending} onClick={() => run.mutate()}>{t('f.refreshNow')}</Button>}
    </Group>
  );
}
