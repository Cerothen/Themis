import { Button, Card, Group, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { KtFieldset } from '../kit/KtFieldset';

/** Devices that know the server but are not enrolled in it, waiting for a parent to approve or reject. */
export function ReconnectCard({ os }: { os?: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['reconnect'], queryFn: () => unwrap(api.GET('/api/v1/reconnect-requests')), enabled: can('devices.enroll') });
  const decide = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'approve' | 'reject' }) => unwrap(api.POST('/api/v1/reconnect-requests/{id}/{decision}', { params: { path: { id, decision } } })),
    onSuccess: () => { void qc.invalidateQueries(); },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const rows = (q.data ?? []).filter((r) => r.status === 'pending' && (!os || r.os === os));
  if (!rows.length) return null;
  return (
    <KtFieldset legend={t('f.waitingToReconnect')}>
      <Stack gap="xs">
        {rows.map((r) => (
          <Card key={r.id} withBorder padding="xs">
            <Group justify="space-between" wrap="wrap">
              <div><Text fw={600}>{r.name || r.model}</Text><Text size="xs" c="dimmed">{r.model} · {r.agentVersion}</Text></div>
              <Group gap="xs">
                <Button size="compact-sm" loading={decide.isPending} onClick={() => decide.mutate({ id: r.id, decision: 'approve' })}>{t('f.approve')}</Button>
                <Button size="compact-sm" color="red" variant="light" onClick={() => decide.mutate({ id: r.id, decision: 'reject' })}>{t('f.reject')}</Button>
              </Group>
            </Group>
          </Card>
        ))}
      </Stack>
    </KtFieldset>
  );
}
