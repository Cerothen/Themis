import { Alert, Button, Card, Group, SimpleGrid, Stack, Text, Title } from '@mantine/core';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { useCan } from '../api/hooks';
import { KtColorDot } from '../kit/KtColorBadge';
import { useFormat } from '../lib/format';
import { useList, type Ent } from '../entities/rest';
import { ReconnectCard } from './ReconnectCard';

/** Dashboard: who and what is set up, and which devices were seen lately. Live widgets arrive with the reports in a later phase. */
export function Dashboard() {
  const { t } = useTranslation();
  const can = useCan();
  const fmt = useFormat();
  const nav = useNavigate();
  const children = useList<Ent>('/children', undefined, can('children.view'));
  const devices = useList<Ent>('/devices', undefined, can('devices.view'));
  const policies = useList<Ent>('/policies', undefined, can('policies.view'));
  const health = useQuery({ queryKey: ['health'], enabled: can('settings.server'), queryFn: () => unwrap(api.GET('/api/v1/health')) });
  const go = (page: string, tab?: string) => () => void (tab ? nav({ to: '/$page/$tab', params: { page, tab } }) : nav({ to: '/$page', params: { page } }));
  const tiles: [string, number | undefined, () => void, boolean][] = [
    [t('nav.children'), children.data?.length, go('children'), can('children.view')],
    [t('nav.devices'), devices.data?.length, go('devices'), can('devices.view')],
    [t('nav.policies'), policies.data?.length, go('policies'), can('policies.view')],
  ];
  return (
    <Stack>
      {health.data?.backupOverdue && <Alert color="yellow">{t('ops.backupOverdue')}</Alert>}
      <SimpleGrid cols={{ base: 1, xs: 3 }}>
        {tiles.filter((x) => x[3]).map(([label, n, onClick]) => (
          <Card key={label} withBorder onClick={onClick} style={{ cursor: 'pointer' }}>
            <Text size="sm" c="dimmed">{label}</Text>
            <Title order={2}>{n ?? '–'}</Title>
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
      {can('devices.view') && (devices.data?.length ?? 0) > 0 && (
        <Card withBorder>
          <Title order={5} mb="xs">{t('f.recentlySeen')}</Title>
          <Stack gap={6}>
            {[...(devices.data ?? [])].sort((a, b) => String(b.lastSeenAt ?? '').localeCompare(String(a.lastSeenAt ?? ''))).slice(0, 8).map((d) => (
              <Group key={d.id} justify="space-between" wrap="nowrap">
                <Group gap={6}><KtColorDot color={d.color} /><Text size="sm">{d.name}</Text></Group>
                <Text size="sm" c="dimmed">{d.lastSeenAt ? fmt.relative(d.lastSeenAt as string) : t('f.never')}</Text>
              </Group>
            ))}
          </Stack>
        </Card>
      )}
    </Stack>
  );
}
