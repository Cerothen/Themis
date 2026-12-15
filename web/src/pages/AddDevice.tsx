import { Alert, Button, Center, Group, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { QRCodeSVG } from 'qrcode.react';
import { useEffect, useState } from 'react';
import { api, unwrap, type Schemas } from '../api/client';
import { KtCommandBlock } from '../kit';

type Enrollment = Schemas['EnrollmentOutputBody'];

/** Creates a single-use enrollment token and shows it as a QR code. */
export function AddDevice() {
  const [enr, setEnr] = useState<Enrollment | null>(null);
  const [now, setNow] = useState(Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);

  async function create() {
    try {
      setEnr(await unwrap(api.POST('/api/v1/enrollment-tokens', { body: {} })));
    } catch (e) {
      notifications.show({ message: (e as Error).message, color: 'red' });
    }
  }

  const left = enr ? Math.max(0, Math.round((Date.parse(enr.expiresAt) - now) / 1000)) : 0;
  return (
    <Stack>
      <Text size="sm">
        Install the app on the tablet, open it, and scan this code. Each code works once and expires after 30 minutes.
      </Text>
      {!enr || left === 0 ? (
        <Group>
          <Button onClick={create}>{enr ? 'Create a new code' : 'Create enrollment code'}</Button>
        </Group>
      ) : (
        <Stack align="flex-start">
          <Center p="md" bg="white" style={{ borderRadius: 8 }}>
            <QRCodeSVG value={enr.qrText} size={220} marginSize={0} />
          </Center>
          <Text size="sm" c="dimmed">
            Expires in {Math.floor(left / 60)}:{String(left % 60).padStart(2, '0')}
          </Text>
          <Text size="sm">Or type these into the app:</Text>
          <KtCommandBlock command={enr.qr.url} />
          <KtCommandBlock command={enr.token} />
          {enr.qr.ca && <Alert color="blue">This server uses a self-signed certificate. The app will pin fingerprint {enr.qr.ca}.</Alert>}
        </Stack>
      )}
    </Stack>
  );
}
