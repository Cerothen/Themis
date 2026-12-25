import { Alert, Button, Card, Group, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { useCan } from '../api/hooks';
import { useList, type Ent } from '../entities/rest';
import { ChildrenNow, DevicesNow, LiveCards, WaitingCard } from './LiveCards';
import { QuickActions } from './QuickActions';
import { ReconnectCard } from './ReconnectCard';

/** Dashboard: who and what is set up, what is waiting for an answer, and what is going on right now. */
export function Dashboard() {
  const { t } = useTranslation();
  const can = useCan();
  const nav = useNavigate();
  const children = useList<Ent>('/children', undefined, can('children.view'));
  const devices = useList<Ent>('/devices', undefined, can('devices.view'));
  const policies = useList<Ent>('/policies', undefined, can('policies.view'));
  const health = useQuery({ queryKey: ['health'], enabled: can('settings.server'), queryFn: () => unwrap(api.GET('/api/v1/health')) });
  const go = (page: string, tab?: string) => () => void (tab ? nav({ to: '/$page/$tab', params: { page, tab } }) : nav({ to: '/$page', params: { page } }));
  const tiles: [string, number | undefined, () => void, boolean, ReactNode?][] = [
    [t('nav.children'), children.data?.length, go('children'), can('children.view'), <ChildrenNow />],
    [t('nav.devices'), devices.data?.length, go('devices'), can('devices.view'), <DevicesNow />],
    [t('nav.policies'), policies.data?.filter((p) => !p.isDefault).length, go('policies'), can('policies.view')],
  ];
  return (
    <Stack>
      {health.data?.backupOverdue && <Alert color="yellow">{t('ops.backupOverdue')}</Alert>}
      {can('children.time') && <QuickActions />}
      <SimpleGrid cols={{ base: 1, xs: 3 }}>
        {tiles.filter((x) => x[3]).map(([label, n, onClick, , now]) => (
          <Card key={label} withBorder onClick={onClick} style={{ cursor: 'pointer' }}>
            <Text size="sm" c="dimmed">{label}</Text>
            <Title order={2}>{n ?? '–'}</Title>
            {!!n && now}
          </Card>
        ))}
      </SimpleGrid>
      {can('children.edit') && children.data?.length === 0 && devices.data?.length === 0 && (
        <Card withBorder>
          <Title order={4} mb="xs">{t('start.title')}</Title>
          <Text size="sm" c="dimmed" mb="sm">{t('start.intro')}</Text>
          <Stack gap="xs">
            <Group justify="space-between" wrap="nowrap"><Text size="sm">{t('start.step1')}</Text><Button size="compact-sm" variant="light" onClick={go('children')}>{t('start.open')}</Button></Group>
            <Group justify="space-between" wrap="nowrap"><Text size="sm">{t('start.step2')}</Text><Button size="compact-sm" variant="light" onClick={go('devices')}>{t('start.open')}</Button></Group>
            <Group justify="space-between" wrap="nowrap"><Text size="sm">{t('start.step3')}</Text><Button size="compact-sm" variant="light" onClick={go('policies', 'defaults')}>{t('start.open')}</Button></Group>
          </Stack>
        </Card>
      )}
      {can('devices.enroll') && <ReconnectCard />}
      {(can('requests.decide') || can('chores.manage')) && <WaitingCard />}
      {(can('children.view') || can('devices.view')) && <LiveCards />}
    </Stack>
  );
}
