import { ActionIcon, Button, FileButton, Group, Select, Stack, Text, Tooltip } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { api, unwrap } from '../api/client';

const fail = (e: unknown) => notifications.show({ color: 'red', message: (e as Error).message });

/** Sends an uploaded APK to one tablet, or uploads a new one first. Admins only. */
export function InstallApp({ deviceId }: { deviceId: string }) {
  const qc = useQueryClient();
  const { data } = useQuery({ queryKey: ['apks'], queryFn: () => unwrap(api.GET('/api/v1/apks')) });
  const [pick, setPick] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const items = data?.items ?? [];

  async function upload(file: File | null) {
    if (!file) return;
    setBusy(true);
    try {
      const x = await unwrap(
        api.POST('/api/v1/apks', {
          body: file as unknown as string,
          bodySerializer: (b: unknown) => b as BodyInit,
          headers: { 'Content-Type': 'application/vnd.android.package-archive' },
        }),
      );
      await qc.invalidateQueries({ queryKey: ['apks'] });
      setPick(x.id);
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }

  async function install() {
    if (!pick) return;
    const x = items.find((a) => a.id === pick);
    try {
      const cmd = await unwrap(
        api.POST('/api/v1/devices/{id}/commands', { params: { path: { id: deviceId } }, body: { kind: 'install_app', payload: { apkId: pick } } }),
      );
      notifications.show({
        color: 'green',
        message: `${x?.label || x?.package}: ${cmd.status === 'delivered' ? 'sent' : 'queued until the tablet connects'}. Device Owner tablets install it silently; others ask the child to tap Install.`,
      });
    } catch (e) {
      fail(e);
    }
  }

  async function remove(id: string) {
    try {
      await unwrap(api.DELETE('/api/v1/apks/{id}', { params: { path: { id } } }));
      if (pick === id) setPick(null);
      qc.invalidateQueries({ queryKey: ['apks'] });
    } catch (e) {
      fail(e);
    }
  }

  return (
    <Stack gap={6}>
      <Text fw={500} size="sm">
        Install an app
      </Text>
      <Group gap="xs" align="flex-end">
        <Select
          placeholder={items.length ? 'Choose an uploaded APK' : 'Upload an APK first'}
          data={items.map((a) => ({ value: a.id, label: `${a.label || a.package} ${a.versionName}` }))}
          value={pick}
          onChange={setPick}
          style={{ flex: 1 }}
          searchable
        />
        <Button onClick={install} disabled={!pick}>
          Install
        </Button>
        <FileButton onChange={upload} accept=".apk,application/vnd.android.package-archive">
          {(props) => (
            <Button variant="default" loading={busy} {...props}>
              Upload APK
            </Button>
          )}
        </FileButton>
        {pick && (
          <Tooltip label="Delete this APK from the server">
            <ActionIcon variant="subtle" color="red" size="lg" onClick={() => remove(pick)} aria-label="Delete APK">
              ✕
            </ActionIcon>
          </Tooltip>
        )}
      </Group>
      <Text size="xs" c="dimmed">
        Uploaded APKs are kept on the server for every tablet. Split APKs (app bundles) aren't supported yet.
      </Text>
    </Stack>
  );
}
