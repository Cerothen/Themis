import { Accordion, Anchor, Button, Center, Group, List, Modal, Stack, Tabs, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconPlus } from '@tabler/icons-react';
import { useMutation } from '@tanstack/react-query';
import { QRCodeSVG } from 'qrcode.react';
import { lazy, Suspense, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { HelpTitle } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { KtCommandBlock } from '../kit/KtCommandBlock';
import { useRegistryText } from '../lib/registryText';
import { ManualCommands } from './ManualCommands';
import ios from '../../../shared/guides/ios.json';
import windows from '../../../shared/guides/windows.json';

const UsbSetup = lazy(() => import('./UsbSetup').then((m) => ({ default: m.UsbSetup })));
const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });

type System = 'android' | 'ios' | 'windows';

/** An installer with this server and a single-use code built in. */
function useApp(os: 'android' | 'windows') {
  const { t } = useTranslation();
  return useMutation({
    mutationFn: async () => {
      const r = await api.POST('/api/v1/enrollments/app', { body: { os }, parseAs: 'blob' });
      if (!r.response.ok) throw new Error(t(r.response.status !== 404 ? 'errors.unknown' : os === 'windows' ? 'add.winNone' : 'usb.noPackage'));
      const url = URL.createObjectURL(r.data as unknown as Blob);
      Object.assign(document.createElement('a'), { href: url, download: os === 'windows' ? 'app-setup.exe' : 'app-preconfigured.apk' }).click();
      setTimeout(() => URL.revokeObjectURL(url), 60_000);
    },
    onError: failed,
  });
}

/** A single-use enrolment code, to scan or to type. */
function Code({ os }: { os: System }) {
  const { t } = useTranslation();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const make = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/enrollments', { body: { os } })), onError: failed });
  const e = make.data;
  const left = e ? Math.max(0, Math.round((Date.parse(e.expiresAt) - now) / 1000)) : 0;
  if (!e || left <= 0) return <Group><Button variant={os === 'windows' ? 'light' : 'filled'} loading={make.isPending} onClick={() => make.mutate()}>{t(e ? 'add.newCode' : 'add.code')}</Button></Group>;
  return (
    <Stack align="flex-start">
      {os === 'android' && <Center p="md" bg="white" style={{ borderRadius: 8 }}><QRCodeSVG value={e.qr} size={220} marginSize={0} /></Center>}
      <Text size="sm" c="dimmed">{t('add.expires', { time: `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}` })}</Text>
      {os === 'android' && <Text size="sm">{t('add.type')}</Text>}
      <KtCommandBlock command={e.serverUrl} />
      <KtCommandBlock command={e.token} />
      <KtCommandBlock command={e.caFingerprint} />
      {os === 'windows' && <><Text size="sm">{t('add.winQuiet')}</Text><KtCommandBlock command={windows.command.replace('{{server}}', e.serverUrl).replace('{{code}}', e.token).replace('{{ca}}', e.caFingerprint)} /></>}
    </Stack>
  );
}

function Android({ opened }: { opened: boolean }) {
  const { t } = useTranslation();
  const app = useApp('android');
  return (
    <Accordion defaultValue="code" variant="separated">
      <Accordion.Item value="code">
        <Accordion.Control>{t('add.byCode')}</Accordion.Control>
        <Accordion.Panel>
          {opened && (
            <Stack>
              <Text size="sm">{t('add.intro')} <Anchor href="/app/android" size="sm">{`${location.origin}/app/android`}</Anchor></Text>
              <Code os="android" />
              <Text size="sm">{t('add.appHint')}</Text>
              <Group><Button variant="light" loading={app.isPending} onClick={() => app.mutate()}>{t('add.app')}</Button></Group>
            </Stack>
          )}
        </Accordion.Panel>
      </Accordion.Item>
      <Accordion.Item value="usb"><Accordion.Control>{t('add.byUsb')}</Accordion.Control><Accordion.Panel>{opened && <Suspense><UsbSetup /></Suspense>}</Accordion.Panel></Accordion.Item>
      <Accordion.Item value="manual"><Accordion.Control>{t('add.byHand')}</Accordion.Control><Accordion.Panel><ManualCommands /></Accordion.Panel></Accordion.Item>
    </Accordion>
  );
}

function Windows() {
  const { t } = useTranslation();
  const word = useRegistryText();
  const app = useApp('windows');
  return (
    <Stack>
      <List type="ordered" size="sm" spacing="xs">{windows.steps.map((s) => <List.Item key={s.id}>{word(s.text)}</List.Item>)}</List>
      <Group><Button loading={app.isPending} onClick={() => app.mutate()}>{t('add.winApp')}</Button></Group>
      <Text size="xs" c="dimmed">{word(windows.smartAppControl)}</Text>
      <Accordion variant="separated">
        <Accordion.Item value="hand">
          <Accordion.Control>{t('add.winHand')}</Accordion.Control>
          <Accordion.Panel>
            <Stack>
              <Text size="sm">{t('add.winCodeHint')} <Anchor href="/app/windows" size="sm">{`${location.origin}/app/windows`}</Anchor></Text>
              <Code os="windows" />
            </Stack>
          </Accordion.Panel>
        </Accordion.Item>
      </Accordion>
    </Stack>
  );
}

function Ios() {
  const word = useRegistryText();
  return (
    <Stack>
      <List type="ordered" size="sm" spacing="xs">{ios.steps.map((s) => <List.Item key={s.id}>{word(s.text)}</List.Item>)}</List>
      <Code os="ios" />
    </Stack>
  );
}

/** The ways to add a device: Android by code, over USB from this browser or with commands; iOS by code; Windows with an installer. */
export function DeviceWays({ os, opened }: { os: System; opened: boolean }) {
  const { t } = useTranslation();
  return (
    <Tabs defaultValue={os}>
      <Tabs.List mb="md">
        <Tabs.Tab value="android">{t('os.android')}</Tabs.Tab>
        <Tabs.Tab value="ios">{t('os.ios')}</Tabs.Tab>
        <Tabs.Tab value="windows">{t('os.windows')}</Tabs.Tab>
      </Tabs.List>
      <Tabs.Panel value="android"><Android opened={opened} /></Tabs.Panel>
      <Tabs.Panel value="ios"><Ios /></Tabs.Panel>
      <Tabs.Panel value="windows"><Windows /></Tabs.Panel>
    </Tabs>
  );
}

export function AddDevice({ os }: { os: System }) {
  const { t } = useTranslation();
  const can = useCan();
  const [opened, setOpened] = useState(false);
  if (!can('devices.enroll')) return null;
  return (
    <>
      <Button leftSection={<IconPlus size={16} />} onClick={() => setOpened(true)}>{t('add.title')}</Button>
      <Modal opened={opened} onClose={() => setOpened(false)} title={<HelpTitle to={WINDOW_HELP.addDevice}>{t('add.title')}</HelpTitle>} size="lg">
        <DeviceWays os={os} opened={opened} />
      </Modal>
    </>
  );
}
