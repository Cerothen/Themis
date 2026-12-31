import { Button, Card, Group, Loader, Modal, Stack, Text, ThemeIcon, Title } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconCheck, IconCircleDashed } from '@tabler/icons-react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { lazy, Suspense, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useList, type Ent } from '../entities/rest';
import { HelpTitle } from '../help/help';
import { WINDOW_HELP } from '../help/topics';

type SetupState = Schemas['Setup'];
/** Needed once in a server's life, so it is only loaded when it is opened. */
const Wizard = lazy(() => import('./SetupWizard'));

/** What there is so far, without the examples. */
function useProgress() {
  const setup = useQuery({ queryKey: ['setup'], queryFn: () => unwrap(api.GET('/api/v1/setup')) }).data;
  const open = !!setup && setup.state !== 'done';
  const children = useList<Ent>('/children', undefined, open).data?.filter((c) => c.id !== setup?.examples?.childId);
  const devices = useList<Ent>('/devices', undefined, open).data?.filter((d) => d.id !== setup?.examples?.deviceId && !d.parentId);
  const apps = useQuery({ queryKey: ['agents'], enabled: open, queryFn: () => unwrap(api.GET('/api/v1/agents')) }).data;
  const ready = !!setup && !!children && !!devices && apps !== undefined;
  return { setup, ready, children: children ?? [], devices: devices ?? [], apps: (apps ?? []).filter((a) => a.isDefault) };
}
export type SetupNow = ReturnType<typeof useProgress>;

/** Dashboard: opens the first setup on a new server, and shows what is left of it until it is finished. */
export function SetupCard() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const now = useProgress();
  const [opened, setOpened] = useState(false);
  const put = useMutation({
    mutationFn: (state: SetupState['state']) => unwrap(api.PUT('/api/v1/setup', { body: { state } })),
    onSuccess: (s) => { qc.setQueryData(['setup'], s); setOpened(false); },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const { setup } = now;
  const fresh = setup?.state === 'new';
  useEffect(() => { if (fresh) setOpened(true); }, [fresh]);
  if (!setup || !now.ready || setup.state === 'done') return null;
  const left: [string, boolean][] = [
    ...(setup.examples ? [[t('setup.left.child'), now.children.length > 0] as [string, boolean]] : []),
    [t('setup.left.apps'), now.apps.length > 0],
    [t('setup.left.device'), now.devices.length > 0],
  ];
  return (
    <>
      <Card withBorder>
        <Title order={4} mb="xs">{t('setup.title')}</Title>
        <Stack gap="xs">
          {left.map(([label, done]) => (
            <Group key={label} gap="xs" wrap="nowrap">
              <ThemeIcon size="sm" radius="xl" variant="light" color={done ? 'green' : 'gray'} aria-label={t(done ? 'setup.left.done' : 'setup.left.open')}>{done ? <IconCheck size={14} /> : <IconCircleDashed size={14} />}</ThemeIcon>
              <Text size="sm">{label}</Text>
            </Group>
          ))}
          <Group gap="xs" mt="xs">
            <Button size="compact-md" onClick={() => setOpened(true)}>{t('setup.goOn')}</Button>
            <Button size="compact-md" variant="subtle" color="gray" loading={put.isPending} onClick={() => put.mutate('done')}>{t('setup.hide')}</Button>
          </Group>
        </Stack>
      </Card>
      <Modal opened={opened} onClose={() => put.mutate('started')} closeOnClickOutside={false} size="lg" title={<HelpTitle to={WINDOW_HELP.setup}>{t('setup.title')}</HelpTitle>}>
        {opened && <Suspense fallback={<Loader size="sm" />}><Wizard now={now} finish={() => put.mutate('done')} finishing={put.isPending} /></Suspense>}
      </Modal>
    </>
  );
}
