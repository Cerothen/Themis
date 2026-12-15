import { Alert, Anchor, Button, CopyButton, FileButton, Group, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap } from '../api/client';
import { useAppRelease } from '../api/hooks';
import { KtField } from '../kit';

const mb = (n: number) => `${(n / 1048576).toFixed(1)} MB`;

/** The app release that tablets enroll with and update to, with an upload to replace it. */
export function AppRelease() {
  const { data } = useAppRelease();
  const qc = useQueryClient();
  const [busy, setBusy] = useState(false);
  const rel = data?.release;

  async function upload(file: File | null) {
    if (!file) return;
    setBusy(true);
    try {
      const st = await unwrap(
        api.PUT('/api/v1/downloads/apk', {
          body: file as unknown as string,
          bodySerializer: (b: unknown) => b as BodyInit,
          headers: { 'Content-Type': 'application/vnd.android.package-archive' },
        }),
      );
      qc.setQueryData(['app-release'], st);
      notifications.show({ color: 'green', message: `Tablets will update to ${st.release?.versionName} at their next check-in.` });
    } catch (e) {
      notifications.show({ color: 'red', message: (e as Error).message });
    } finally {
      setBusy(false);
    }
  }

  return (
    <Stack>
      {rel ? (
        <>
          <KtField label="Version">
            <Text size="sm" ff="monospace">
              {rel.versionName} ({rel.versionCode})
            </Text>
          </KtField>
          <KtField label="Package">
            <Text size="sm" ff="monospace">
              {rel.package}
            </Text>
          </KtField>
          <KtField label="Size">
            <Text size="sm">{mb(rel.size)}</Text>
          </KtField>
          <KtField label="Public download">
            <Group gap="xs">
              <Anchor href={`${window.location.origin}/app`} target="_blank" rel="noopener" size="sm" ff="monospace">
                {window.location.origin}/app
              </Anchor>
              <CopyButton value={`${window.location.origin}/app`}>
                {({ copied, copy }) => (
                  <Button size="compact-xs" variant="default" onClick={copy}>
                    {copied ? 'Copied' : 'Copy'}
                  </Button>
                )}
              </CopyButton>
            </Group>
            <Text size="xs" c="dimmed">
              No sign-in needed. Open it in a tablet's browser to install the app, then set it up in the app. It has no settings for this server built
              in.
            </Text>
          </KtField>
        </>
      ) : (
        <Text size="sm" c="dimmed">
          {data?.error
            ? `The file at ${data.path} isn't a readable APK: ${data.error}`
            : `No release yet. Upload the signed release APK, or place it at ${data?.path ?? 'apk/release.apk'}.`}
        </Text>
      )}
      <Alert variant="light" color="yellow">
        Tablets set up as Device Owner install a newer release silently; other tablets ask the child to tap Install. Use a release signed with the
        same key and package ID, or tablets can't update and Device Owner has to be removed first.
      </Alert>
      <Group>
        <FileButton onChange={upload} accept=".apk,application/vnd.android.package-archive">
          {(props) => (
            <Button {...props} loading={busy}>
              Upload a new release
            </Button>
          )}
        </FileButton>
      </Group>
    </Stack>
  );
}
