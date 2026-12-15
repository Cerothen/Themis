import { Alert, Button, Group, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useEffect, useState } from 'react';
import { api, unwrap } from '../api/client';

function keyBytes(base64url: string): Uint8Array<ArrayBuffer> {
  const pad = '='.repeat((4 - (base64url.length % 4)) % 4);
  const raw = atob((base64url + pad).replace(/-/g, '+').replace(/_/g, '/'));
  const out = new Uint8Array(new ArrayBuffer(raw.length));
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out;
}

const supported = () => 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;

/** Turns Web Push on or off for this browser. */
export function PushSettings() {
  const [sub, setSub] = useState<PushSubscription | null>(null);
  const [busy, setBusy] = useState(false);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    if (!supported()) return;
    navigator.serviceWorker.ready
      .then((reg) => reg.pushManager.getSubscription())
      .then((s) => {
        setSub(s);
        setReady(true);
      })
      .catch(() => setReady(true));
  }, []);

  async function turnOn() {
    setBusy(true);
    try {
      if ((await Notification.requestPermission()) !== 'granted') throw new Error('Notifications are blocked for this site in the browser settings.');
      const { publicKey } = await unwrap(api.GET('/api/v1/push/key'));
      const reg = await navigator.serviceWorker.ready;
      const s = await reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(publicKey) });
      const j = s.toJSON();
      await unwrap(api.PUT('/api/v1/push/subscriptions', { body: { endpoint: j.endpoint!, keys: { p256dh: j.keys!.p256dh, auth: j.keys!.auth } } }));
      setSub(s);
      notifications.show({ color: 'green', message: 'Notifications are on for this browser.' });
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    } finally {
      setBusy(false);
    }
  }

  async function turnOff() {
    if (!sub) return;
    setBusy(true);
    try {
      await api.DELETE('/api/v1/push/subscriptions', { params: { query: { endpoint: sub.endpoint } } });
      await sub.unsubscribe();
      setSub(null);
    } finally {
      setBusy(false);
    }
  }

  if (!supported())
    return (
      <Alert color="yellow">
        This browser can't receive notifications. On an iPhone or iPad, first add this site to the Home Screen (Share › Add to Home Screen) and open it
        from there.
      </Alert>
    );
  if (!window.isSecureContext)
    return <Alert color="yellow">Notifications need the site to be opened over HTTPS.</Alert>;
  return (
    <Stack>
      <Text size="sm">
        Get a notification on this phone or computer when a child asks for more time, even when this page is closed. Turn it on in each browser you
        use. Only parents who can approve requests are notified.
      </Text>
      <Group>
        {sub ? (
          <>
            <Text size="sm" c="green">
              On for this browser
            </Text>
            <Button variant="default" onClick={turnOff} loading={busy}>
              Turn off
            </Button>
          </>
        ) : (
          <Button onClick={turnOn} loading={busy} disabled={!ready}>
            Turn on notifications here
          </Button>
        )}
      </Group>
    </Stack>
  );
}
