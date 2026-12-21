import { Button, Card, FileInput, Group, Select, Stack, Text, TextInput, Anchor } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { errorText } from '../api/errors';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { useFormat } from '../lib/format';

const OSES = ['android', 'windows', 'macos', 'ios'] as const;

/** Settings > Agents: the packages devices download from /app. */
export function Agents() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['agents'], queryFn: () => unwrap(api.GET('/api/v1/agents')) });
  const reload = () => void qc.invalidateQueries({ queryKey: ['agents'] });
  const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
  const [os, setOs] = useState<string>('android');
  const [version, setVersion] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const upload = useMutation({
    mutationFn: () => {
      const form = new FormData();
      form.set('os', os);
      if (os !== 'android') form.set('version', version);
      form.set('file', file!);
      // openapi-fetch sends a FormData body as multipart.
      return unwrap(api.POST('/api/v1/agents', { body: form as never, bodySerializer: (b) => b as unknown as FormData }));
    },
    onSuccess: () => { setFile(null); setVersion(''); reload(); notifications.show({ message: t('common.saved'), color: 'green' }); },
    onError: failed,
  });
  const setDefault = useMutation({ mutationFn: (id: string) => unwrap(api.PUT('/api/v1/agents/{id}/default', { params: { path: { id } } })), onSuccess: reload, onError: failed });
  const remove = useMutation({ mutationFn: (id: string) => unwrap(api.DELETE('/api/v1/agents/{id}', { params: { path: { id } } })), onSuccess: reload, onError: failed });
  return (
    <Stack>
      <KtFieldset legend={t('ops.upload')}>
        <Group align="flex-end">
          <Select label={t('ops.system')} allowDeselect={false} data={OSES.map((o) => ({ value: o, label: t(`os.${o}`) }))} value={os} onChange={(v) => v && setOs(v)} />
          {os !== 'android' && <TextInput label={t('ops.version')} value={version} onChange={(e) => setVersion(e.currentTarget.value)} />}
          <FileInput label={t('ops.file')} value={file} onChange={setFile} style={{ flex: 1, minWidth: 200 }} />
          <Button disabled={!file || (os !== 'android' && !version.trim())} loading={upload.isPending} onClick={() => upload.mutate()}>{t('ops.upload')}</Button>
        </Group>
        <Text size="xs" c="dimmed">{t('ops.downloadAt')} <Anchor href="/app" size="xs">{`${location.origin}/app`}</Anchor></Text>
      </KtFieldset>
      <Card withBorder>
        <KtDataTable
          rows={q.data ?? []}
          id={(r) => r.id}
          loading={q.isLoading}
          columns={[
            { key: 'name', title: t('f.name'), card: 'title', value: (r) => r.name },
            { key: 'os', title: t('ops.system'), card: 'kv', filter: 'select', value: (r) => t(`os.${r.os as (typeof OSES)[number]}`) },
            { key: 'version', title: t('ops.version'), card: 'kv', value: (r) => r.version },
            { key: 'createdAt', title: t('f.when'), card: 'kv', value: (r) => r.createdAt, render: (r) => fmt.dateTime(r.createdAt) },
            { key: 'isDefault', title: t('ops.served'), card: 'badge', value: (r) => (r.isDefault ? t('ops.default') : '') },
          ]}
          actions={[
            { label: t('ops.makeDefault'), hidden: (r) => r.isDefault, onClick: (r) => setDefault.mutate(r.id) },
            { label: t('common.delete'), color: 'red', onClick: async (r) => { if (await confirm({ title: t('ops.deletePackage'), body: r.name, confirmLabel: t('common.delete'), danger: true })) remove.mutate(r.id); } },
          ]}
        />
      </Card>
    </Stack>
  );
}
