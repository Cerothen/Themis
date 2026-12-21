import { Alert, Anchor, Badge, Button, FileButton, Group, Loader, Modal, Stack, Table, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { useCan } from '../api/hooks';
import { useConfirm } from '../kit/KtConfirm';
import { useFormat } from '../lib/format';

interface Entry { name: string; dir?: boolean; size?: number; modified?: string }

const HOME = '/storage/emulated/0';
const join = (dir: string, name: string) => `${dir === '/' ? '' : dir}/${name}`;
const parent = (dir: string) => dir.slice(0, dir.lastIndexOf('/')) || '/';

/** Browse a device's files. Listings and changes are commands the device answers. */
function Browser({ id }: { id: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const can = useCan();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const write = can('devices.files.write');
  const [dir, setDir] = useState(HOME);
  const [list, setList] = useState<string | null>(null);
  const [folder, setFolder] = useState('');
  const failed = (e: unknown) => notifications.show({ message: (e as Error).message, color: 'red' });
  const command = (kind: string, path: string) => unwrap(api.POST('/api/v1/devices/{id}/commands', { params: { path: { id } }, body: { kind, payload: { path } } }));
  const open = useMutation({ mutationFn: (path: string) => command('file_list', path), onSuccess: (c, path) => { setDir(path); setList(c.id); }, onError: failed });
  const change = useMutation({ mutationFn: (v: { kind: string; path: string }) => command(v.kind, v.path), onSuccess: () => { setFolder(''); open.mutate(dir); }, onError: failed });
  const listing = open.mutate;
  useEffect(() => { listing(HOME); }, [listing]);
  const result = useQuery({
    queryKey: ['device-command', id, list],
    enabled: !!list,
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/commands/{command}', { params: { path: { id, command: list! } } })),
    refetchInterval: (q) => (q.state.data && ['done', 'failed', 'cancelled'].includes(q.state.data.status) ? false : 1500),
  });
  const transfers = useQuery({
    queryKey: ['transfers', id],
    queryFn: () => unwrap(api.GET('/api/v1/devices/{id}/transfers', { params: { path: { id } } })),
    refetchInterval: (q) => (q.state.data?.some((x) => x.status === 'pending' || x.status === 'transferring') ? 2000 : false),
  });
  const moved = () => void qc.invalidateQueries({ queryKey: ['transfers', id] });
  const fetchFile = useMutation({ mutationFn: (path: string) => unwrap(api.POST('/api/v1/devices/{id}/transfers', { params: { path: { id } }, body: { path } })), onSuccess: moved, onError: failed });
  const upload = useMutation({
    mutationFn: (file: File) => {
      const form = new FormData();
      form.set('path', join(dir, file.name));
      form.set('file', file);
      return unwrap(api.POST('/api/v1/devices/{id}/uploads', { params: { path: { id } }, body: form as never, bodySerializer: (b) => b as unknown as FormData }));
    },
    onSuccess: moved,
    onError: failed,
  });
  const status = result.data?.status;
  const entries = ((result.data?.result as { entries?: Entry[] } | undefined)?.entries ?? []).slice().sort((a, b) => Number(!!b.dir) - Number(!!a.dir) || a.name.localeCompare(b.name));
  const remove = async (e: Entry) => {
    // Folders take everything in them, so their name has to be typed.
    if (await confirm({ title: t('files.delete'), body: join(dir, e.name), typed: e.dir ? e.name : undefined, confirmLabel: t('common.delete'), danger: true })) change.mutate({ kind: 'file_delete', path: join(dir, e.name) });
  };
  return (
    <Stack>
      <Group justify="space-between">
        <Group gap="xs">
          <Button size="compact-sm" variant="light" disabled={dir === '/'} onClick={() => open.mutate(parent(dir))}>{t('files.up')}</Button>
          <Text size="sm" style={{ wordBreak: 'break-all' }}>{dir}</Text>
        </Group>
        <Button size="compact-sm" variant="default" onClick={() => open.mutate(dir)}>{t('files.reload')}</Button>
      </Group>
      {status === 'failed' && <Alert color="red">{(result.data?.result as { error?: string })?.error || t('files.failed')}</Alert>}
      {(status === 'queued' || status === 'delivered' || open.isPending) && <Group gap="xs"><Loader size="sm" /><Text size="sm" c="dimmed">{t('files.waiting')}</Text></Group>}
      {status === 'done' && (
        <Table striped withTableBorder>
          <Table.Tbody>
            {entries.length === 0 && <Table.Tr><Table.Td><Text size="sm" c="dimmed">{t('common.empty')}</Text></Table.Td></Table.Tr>}
            {entries.map((e) => (
              <Table.Tr key={e.name}>
                <Table.Td style={{ wordBreak: 'break-all' }}>
                  {e.dir ? <Anchor component="button" size="sm" onClick={() => open.mutate(join(dir, e.name))}>{`${e.name}/`}</Anchor> : <Text size="sm">{e.name}</Text>}
                </Table.Td>
                <Table.Td><Text size="xs" c="dimmed">{e.dir ? '' : fmt.number(e.size ?? 0)}</Text></Table.Td>
                <Table.Td>
                  <Group gap={4} justify="flex-end" wrap="nowrap">
                    {!e.dir && <Button size="compact-xs" variant="light" onClick={() => fetchFile.mutate(join(dir, e.name))}>{t('files.fetch')}</Button>}
                    {write && <Button size="compact-xs" variant="subtle" color="red" onClick={() => void remove(e)}>{t('common.delete')}</Button>}
                  </Group>
                </Table.Td>
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
      {write && (
        <Group align="flex-end">
          <FileButton onChange={(f) => f && upload.mutate(f)}>{(props) => <Button {...props} variant="light" loading={upload.isPending}>{t('files.upload')}</Button>}</FileButton>
          <TextInput label={t('files.newFolder')} value={folder} onChange={(e) => setFolder(e.currentTarget.value)} />
          <Button variant="default" disabled={!folder.trim() || folder.includes('/')} onClick={() => change.mutate({ kind: 'file_mkdir', path: join(dir, folder.trim()) })}>{t('files.create')}</Button>
        </Group>
      )}
      {!!transfers.data?.length && (
        <Stack gap={4}>
          <Text size="sm" fw={600}>{t('files.transfers')}</Text>
          {transfers.data.map((x) => (
            <Group key={x.id} gap="xs" wrap="nowrap">
              <Badge variant="light">{t(`files.status.${x.status}`)}</Badge>
              <Text size="xs" style={{ wordBreak: 'break-all', flex: 1 }}>{`${x.direction === 'upload' ? '↑' : '↓'} ${x.path}`}</Text>
              {x.direction === 'download' && x.status === 'done' && <Anchor size="xs" href={`/api/v1/transfers/${x.id}/content`}>{t('files.save')}</Anchor>}
              {x.error && <Text size="xs" c="red">{x.error}</Text>}
            </Group>
          ))}
          <Text size="xs" c="dimmed">{t('files.expires')}</Text>
        </Stack>
      )}
    </Stack>
  );
}

/** A button on the device window that opens its files. */
export function DeviceFiles({ id }: { id: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const [opened, setOpened] = useState(false);
  if (!can('devices.files')) return null;
  return (
    <Group>
      <Button variant="light" onClick={() => setOpened(true)}>{t('files.title')}</Button>
      <Modal opened={opened} onClose={() => setOpened(false)} title={t('files.title')} size="xl" zIndex={400}>
        {opened && <Browser id={id} />}
      </Modal>
    </Group>
  );
}
