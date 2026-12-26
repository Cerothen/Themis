import { Alert, Badge, Button, Checkbox, Group, Modal, ScrollArea, Stack, Table, Text, TextInput } from '@mantine/core';
import { useMutation, useQuery } from '@tanstack/react-query';
import { IconPlus } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useDeviceStates } from '../entities';
import { useList } from '../entities/rest';
import { HelpTitle } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { AppName } from '../kit/AppName';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { KtDeviceState, type DeviceState } from '../kit/KtDeviceState';
import { useEditor } from '../kit/KtEditorStack';
import { byName } from '../kit/KtOrderedLinks';
import { useFormat } from '../lib/format';
import { newerSoftware, oneOfEach, softwareKey, softwareQuery, titled, type Software } from '../lib/software';
import { failed } from './DeviceWindow';
import { STORE_NAMES, useActivate, useReloadSoftware } from './SoftwareEditor';

/** Chooses devices and installs the software on all of them; each pair then says what came of it. */
function PushDialog({ os, chosen, onClose }: { os: string; chosen: Software[]; onClose: () => void }) {
  const { t } = useTranslation();
  const more = useDeviceStates();
  const list = useList('/devices', { os });
  const devices = (list.data ?? []).map(more).sort((a, b) => byName(a.name, b.name));
  const [on, setOn] = useState<string[]>([]);
  const [find, setFind] = useState('');
  const files = oneOfEach(chosen).sort((a, b) => byName(a.name, b.name));
  const shown = devices.filter((d) => d.name.toLowerCase().includes(find.trim().toLowerCase()));
  const picked = shown.filter((d) => on.includes(d.id)).length;
  const push = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/app-files/push', { body: { fileIds: files.map((f) => f.id), deviceIds: on } })), onError: failed });
  const result = (r: Schemas['PushResult']) => ({ key: `${r.deviceId} ${r.fileId}`, device: devices.find((d) => d.id === r.deviceId)?.name ?? '', file: files.find((f) => f.id === r.fileId), error: r.error });
  return (
    <Modal opened onClose={onClose} size="lg" title={<HelpTitle to={WINDOW_HELP.pushSoftware}>{t('sw.pushTitle')}</HelpTitle>}>
      <Stack>
        <Group gap={6}>{files.map((f) => <Badge key={f.id} variant="light" tt="none">{titled(f)}</Badge>)}</Group>
        {files.length < chosen.length && <Text size="xs" c="dimmed">{t('sw.oneVersion')}</Text>}
        {push.data ? (
          <>
            <Text size="sm">{t('sw.pushed')}</Text>
            <ScrollArea.Autosize mah="50vh">
              <Table>
                <Table.Thead><Table.Tr><Table.Th>{t('rep.device')}</Table.Th><Table.Th>{t('tabs.software')}</Table.Th><Table.Th>{t('dev.tab.status')}</Table.Th></Table.Tr></Table.Thead>
                <Table.Tbody>
                  {push.data.map(result).map((r) => (
                    <Table.Tr key={r.key}>
                      <Table.Td>{r.device}</Table.Td>
                      <Table.Td>{r.file && titled(r.file)}</Table.Td>
                      <Table.Td>{r.error ? <Text size="sm" c="red">{r.error}</Text> : <Badge size="sm" variant="light" color="green">{t('sw.sent')}</Badge>}</Table.Td>
                    </Table.Tr>
                  ))}
                </Table.Tbody>
              </Table>
            </ScrollArea.Autosize>
            <Group justify="flex-end"><Button onClick={onClose}>{t('common.close')}</Button></Group>
          </>
        ) : (
          <>
            {devices.length > 8 && <TextInput size="xs" placeholder={t('links.find')} aria-label={t('links.find')} value={find} onChange={(e) => setFind(e.currentTarget.value)} />}
            {devices.length === 0 && !list.isLoading ? <Text c="dimmed" size="sm">{t('sw.noDevices')}</Text> : (
              <Checkbox fw={600} label={t('sw.allDevices')} disabled={!shown.length} checked={shown.length > 0 && picked === shown.length} indeterminate={picked > 0 && picked < shown.length}
                onChange={(e) => { const ids = shown.map((d) => d.id); setOn(e.currentTarget.checked ? [...new Set([...on, ...ids])] : on.filter((x) => !ids.includes(x))); }} />
            )}
            <ScrollArea.Autosize mah="50vh">
              <Stack gap="xs">
                {shown.map((d) => (
                  <Group key={d.id} justify="space-between" wrap="nowrap">
                    <Checkbox label={d.name} checked={on.includes(d.id)} onChange={(e) => setOn(e.currentTarget.checked ? [...on, d.id] : on.filter((x) => x !== d.id))} />
                    {!!d.state && <KtDeviceState state={d.state as DeviceState} />}
                  </Group>
                ))}
              </Stack>
            </ScrollArea.Autosize>
            <Group justify="flex-end">
              <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
              <Button disabled={!on.length} loading={push.isPending} onClick={() => push.mutate()}>{t('sw.pushTo', { count: on.length })}</Button>
            </Group>
          </>
        )}
      </Stack>
    </Modal>
  );
}

/** Software > a system: every version on this server, which one devices get, and installing on many devices at once. */
export function SoftwareTab({ os }: { os: string }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const ed = useEditor();
  const confirm = useConfirm();
  const reload = useReloadSoftware();
  const activate = useActivate();
  const q = useQuery(softwareQuery);
  const [pushing, setPushing] = useState<Software[] | null>(null);
  const rows = (q.data ?? []).filter((f) => f.os === os);
  const versions = (f: Software) => rows.filter((x) => softwareKey(x) === softwareKey(f));
  const newest = (f: Software) => versions(f).every((x) => x === f || newerSoftware(f, x));
  const drop = useMutation({ mutationFn: (id: string) => unwrap(api.DELETE('/api/v1/app-files/{id}', { params: { path: { id } } })), onSuccess: reload, onError: failed });
  const remove = async (f: Software) => {
    const last = versions(f).length === 1;
    if (await confirm({ title: t('sw.deleteTitle'), body: `${titled(f)}. ${t(last ? 'sw.deleteLast' : 'sw.deleteVersion')}`, confirmLabel: t('common.delete'), danger: true })) drop.mutate(f.id);
  };
  // Nothing can be sent to a system without an app of its own.
  const pushes = os !== 'macos';
  return (
    <Stack>
      <Group justify="space-between" align="flex-start">
        <Text size="sm" c="dimmed" style={{ flex: '1 1 300px' }}>{t('sw.hint')}</Text>
        <Button leftSection={<IconPlus size={16} />} onClick={() => ed.open('app-file', null, undefined, { os })}>{t(os === 'ios' ? 'sw.add' : 'sw.upload')}</Button>
      </Group>
      {!pushes && <Alert color="blue" variant="light">{t('sw.noMac')}</Alert>}
      {q.error && <Text c="red">{errorText(q.error)}</Text>}
      <KtDataTable
        rows={rows}
        id={(f) => f.id}
        loading={q.isLoading}
        empty={t('sw.none')}
        onOpen={(f) => ed.open('app-file', f.id)}
        openLabel={t('common.edit')}
        rowLook={(f) => ({ bold: newest(f), highlight: f.active })}
        bulkActions={pushes ? [{ label: t('sw.push'), onClick: setPushing }] : undefined}
        columns={[
          { key: 'name', title: t('f.name'), card: 'title', filter: 'text', width: 210, search: (f) => `${f.name}\n${f.packageName ?? ''}\n${f.fileName ?? ''}`, value: (f) => f.name, render: (f) => <AppName id={f.packageName || f.name} label={f.name} /> },
          { key: 'packageName', title: t(os === 'android' ? 'f.packageName' : os === 'windows' ? 'f.programName' : 'f.bundleId'), card: 'kv', filter: 'text', value: (f) => f.packageName ?? '', render: (f) => f.packageName ? <Text size="sm" fw="inherit" style={{ wordBreak: 'break-all' }}>{f.packageName}</Text> : <Text size="xs" c="dimmed">{t('sw.noId')}</Text> },
          { key: 'version', title: t('ops.version'), card: 'kv', width: 140, value: (f) => f.version ?? '', render: (f) => <Group component="span" gap={6} wrap="nowrap">{f.version}{versions(f).length > 1 && newest(f) && <Badge component="span" size="xs" color="teal">{t('ops.latest')}</Badge>}</Group> },
          { key: 'active', title: t('dev.tab.status'), card: 'badge', filter: 'select', value: (f) => (f.active ? t('sw.active') : ''), render: (f) => f.active && <Badge size="sm" variant="light" color="green">{t('sw.active')}</Badge> },
          { key: 'source', title: t('sw.source'), card: 'kv', filter: 'select', value: (f) => (f.source === 'file' ? t('sw.file') : STORE_NAMES[f.source]) },
          { key: 'size', title: t('inst.size'), card: 'kv', value: (f) => f.size, render: (f) => (f.source === 'file' ? t('inst.mb', { n: fmt.number(Math.max(0.1, Math.round(f.size / 1e5) / 10)) }) : '') },
          { key: 'createdAt', title: t('f.when'), card: 'kv', value: (f) => f.createdAt, render: (f) => fmt.dateTime(f.createdAt) },
        ]}
        actions={[
          ...(pushes ? [{ label: t('sw.push'), onClick: (f: Software) => setPushing([f]) }] : []),
          { label: t('sw.makeActive'), hidden: (f) => f.active, onClick: (f) => activate.mutate(f.id) },
          // The active version goes last.
          { label: t('common.delete'), color: 'red', hidden: (f) => f.active && versions(f).length > 1, onClick: (f) => void remove(f) },
        ]}
      />
      {pushing && <PushDialog os={os} chosen={pushing} onClose={() => setPushing(null)} />}
    </Stack>
  );
}
