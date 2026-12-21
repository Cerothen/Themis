import { Accordion, Anchor, Button, Center, Group, Modal, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { IconPlus } from '@tabler/icons-react';
import { useMutation } from '@tanstack/react-query';
import { QRCodeSVG } from 'qrcode.react';
import { lazy, Suspense, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { KtCommandBlock } from '../kit/KtCommandBlock';
import { ManualCommands } from './ManualCommands';

const UsbSetup = lazy(() => import('./UsbSetup').then((m) => ({ default: m.UsbSetup })));
const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });

/** A single-use enrolment code: scan it, type it, or download the app with it built in. */
function Code() {
  const { t } = useTranslation();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const make = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/enrollments', { body: { os: 'android' } })), onError: failed });
  const app = useMutation({
    mutationFn: async () => {
      const r = await api.POST('/api/v1/enrollments/app', { body: { os: 'android' }, parseAs: 'blob' });
      if (!r.response.ok) throw new Error(t(r.response.status === 404 ? 'usb.noPackage' : 'errors.unknown'));
      const url = URL.createObjectURL(r.data as unknown as Blob);
      Object.assign(document.createElement('a'), { href: url, download: 'app-preconfigured.apk' }).click();
      setTimeout(() => URL.revokeObjectURL(url), 60_000);
    },
    onError: failed,
  });
  const e = make.data;
  const left = e ? Math.max(0, Math.round((Date.parse(e.expiresAt) - now) / 1000)) : 0;
  return (
    <Stack>
      <Text size="sm">
        {t('add.intro')} <Anchor href="/app/android" size="sm">{`${location.origin}/app/android`}</Anchor>
      </Text>
      {e && left > 0 ? (
        <Stack align="flex-start">
          <Center p="md" bg="white" style={{ borderRadius: 8 }}><QRCodeSVG value={e.qr} size={220} marginSize={0} /></Center>
          <Text size="sm" c="dimmed">{t('add.expires', { time: `${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}` })}</Text>
          <Text size="sm">{t('add.type')}</Text>
          <KtCommandBlock command={e.serverUrl} />
          <KtCommandBlock command={e.token} />
          <KtCommandBlock command={e.caFingerprint} />
        </Stack>
      ) : <Group><Button loading={make.isPending} onClick={() => make.mutate()}>{t(e ? 'add.newCode' : 'add.code')}</Button></Group>}
      <Text size="sm">{t('add.appHint')}</Text>
      <Group><Button variant="light" loading={app.isPending} onClick={() => app.mutate()}>{t('add.app')}</Button></Group>
    </Stack>
  );
}

/** Adding an Android device: by code, over USB from this browser, or with commands from a computer. */
export function AddDevice() {
  const { t } = useTranslation();
  const can = useCan();
  const [opened, setOpened] = useState(false);
  if (!can('devices.enroll')) return null;
  return (
    <>
      <Button leftSection={<IconPlus size={16} />} onClick={() => setOpened(true)}>{t('add.title')}</Button>
      <Modal opened={opened} onClose={() => setOpened(false)} title={t('add.title')} size="lg">
        <Accordion defaultValue="code" variant="separated">
          <Accordion.Item value="code"><Accordion.Control>{t('add.byCode')}</Accordion.Control><Accordion.Panel>{opened && <Code />}</Accordion.Panel></Accordion.Item>
          <Accordion.Item value="usb"><Accordion.Control>{t('add.byUsb')}</Accordion.Control><Accordion.Panel>{opened && <Suspense><UsbSetup /></Suspense>}</Accordion.Panel></Accordion.Item>
          <Accordion.Item value="manual"><Accordion.Control>{t('add.byHand')}</Accordion.Control><Accordion.Panel><ManualCommands /></Accordion.Panel></Accordion.Item>
        </Accordion>
      </Modal>
    </>
  );
}
