import { Alert, Button, Card, Group, NumberInput, PasswordInput, Select, Stack, Switch, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { info } from '../help/help';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { useFormat } from '../lib/format';

type Settings = Schemas['BackupSettings'];
type Run = Schemas['BackupRun'];

function useBytes() {
  const fmt = useFormat();
  return (n: number) => {
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    while (n >= 1024 && i < units.length - 1) { n /= 1024; i++; }
    return `${fmt.number(Math.round(n * 10) / 10)} ${units[i]}`;
  };
}

export function HealthCard() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const size = useBytes();
  const q = useQuery({ queryKey: ['health'], queryFn: () => unwrap(api.GET('/api/v1/health')), refetchInterval: 30_000 });
  const h = q.data;
  if (!h) return null;
  const rows: [string, string][] = [
    [t('ops.version'), h.version],
    [t('ops.runningSince'), fmt.dateTime(h.startedAt)],
    [t('ops.database'), size(h.databaseBytes)],
    [t('ops.dataDir'), size(h.dataBytes)],
    [t('ops.media'), h.maxBytes ? `${size(h.mediaBytes)} / ${size(h.maxBytes)}` : size(h.mediaBytes)],
    [t('ops.devicesOnline'), `${fmt.number(h.devicesOnline)} / ${fmt.number(h.devices)}`],
    [t('ops.lastBackup'), h.lastBackupAt ? fmt.dateTime(h.lastBackupAt) : t('ops.never')],
  ];
  return (
    <Card withBorder>
      <Stack gap="xs">
        {h.backupOverdue && <Alert color="yellow">{t('ops.backupOverdue')}</Alert>}
        {rows.map(([k, v]) => (
          <Group key={k} gap="xs" wrap="nowrap"><Text size="sm" c="dimmed" w={160}>{k}</Text><Text size="sm">{v}</Text></Group>
        ))}
      </Stack>
    </Card>
  );
}

export function BackupsCard() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const size = useBytes();
  const qc = useQueryClient();
  const confirm = useConfirm();
  const q = useQuery({ queryKey: ['backups'], queryFn: () => unwrap(api.GET('/api/v1/backups')) });
  const [s, setS] = useState<Settings | null>(null);
  const [pass, setPass] = useState('');
  // A backup holds every key and password, so only administrators fetch one or change its passphrase.
  const admin = useCan()('admin');
  useEffect(() => { if (q.data && !s) setS(q.data.settings); }, [q.data, s]);
  const reload = () => { void qc.invalidateQueries({ queryKey: ['backups'] }); void qc.invalidateQueries({ queryKey: ['health'] }); };
  const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
  const save = useMutation({
    mutationFn: (passphrase: string | undefined) => unwrap(api.PUT('/api/v1/backups/settings', { body: { ...s!, passphrase } })),
    onSuccess: () => { setPass(''); reload(); notifications.show({ message: t('common.saved'), color: 'green' }); },
    onError: failed,
  });
  const run = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/backups/run')),
    onSuccess: (r) => { reload(); notifications.show(r.ok ? { message: t('ops.backupDone'), color: 'green' } : { message: r.error ?? '', color: 'red' }); },
    onError: failed,
  });
  const drop = useMutation({
    mutationFn: async (rows: Run[]) => { for (const { id } of rows) await unwrap(api.DELETE('/api/v1/backups/{id}', { params: { path: { id } } })); },
    onSuccess: () => notifications.show({ message: t('f.deleted'), color: 'green' }),
    onError: failed,
    // Those before a failed one are gone.
    onSettled: reload,
  });
  const remove = async (rows: Run[]) => {
    const list = rows.map((r) => ({ id: r.id, label: [fmt.dateTime(r.startedAt), r.file ? size(r.size) : t('ops.noFile')].join(' · ') }));
    if (await confirm({ title: t('ops.deleteBackups', { count: rows.length }), body: t('ops.deleteBackupsBody'), list, listTitle: t('ops.backups'), confirmLabel: t('common.delete'), danger: true })) drop.mutate(rows);
  };
  if (!s) return null;
  return (
    <Card withBorder>
      <Stack>
        <Switch label={t('ops.scheduled')} checked={s.enabled} onChange={(e) => setS({ ...s, enabled: e.currentTarget.checked })} />
        <Group grow align="flex-start">
          <Select label={t('ops.frequency')} allowDeselect={false} data={[{ value: 'daily', label: t('ops.daily') }, { value: 'weekly', label: t('ops.weekly') }]} value={s.frequency} onChange={(v) => v && setS({ ...s, frequency: v as Settings['frequency'] })} />
          <NumberInput label={t('ops.keep')} description={t('ops.keepHint')} min={0} max={365} allowDecimal={false} value={s.keep} onChange={(v) => setS({ ...s, keep: Number(v) || 0 })} />
        </Group>
        <Switch {...info('includeMedia', t('ops.includeMedia'))} checked={s.includeMedia} onChange={(e) => setS({ ...s, includeMedia: e.currentTarget.checked })} />
        <PasswordInput disabled={!admin} {...info('passphrase', t('ops.passphrase'))} description={q.data?.hasPassphrase ? t('ops.passphraseSet') : t('ops.passphraseNone')} autoComplete="new-password" value={pass} onChange={(e) => setPass(e.currentTarget.value)} />
        {!q.data?.hasPassphrase && !pass && <Alert color="yellow">{t('ops.unencrypted')}</Alert>}
        <Group justify="flex-end">
          {admin && q.data?.hasPassphrase && <Button variant="subtle" color="orange" onClick={() => save.mutate('')}>{t('ops.removePassphrase')}</Button>}
          <Button variant="light" loading={run.isPending} onClick={() => run.mutate()}>{t('ops.backUpNow')}</Button>
          <Button loading={save.isPending} onClick={() => save.mutate(pass || undefined)}>{t('common.save')}</Button>
        </Group>
        <KtDataTable
          rows={q.data?.runs ?? []}
          id={(r) => r.id}
          onBulkDelete={admin ? (rows) => void remove(rows) : undefined}
          actions={admin ? [{ label: t('common.delete'), color: 'red', onClick: (r) => void remove([r]) }] : undefined}
          columns={[
            { key: 'startedAt', title: t('f.when'), card: 'title', value: (r) => r.startedAt, render: (r) => fmt.dateTime(r.startedAt) },
            { key: 'ok', title: t('n.state'), card: 'badge', value: (r) => (r.ok ? t('ops.ok') : r.error ?? '') },
            { key: 'size', title: t('ops.size'), card: 'kv', value: (r) => r.size, render: (r) => size(r.size) },
            { key: 'file', title: t('ops.file'), card: 'kv', sortable: false, value: (r) => r.file ?? '', render: (r) => (r.file && admin ? <Button size="compact-sm" variant="light" component="a" href={`/api/v1/backups/${r.id}/download`}>{t('ops.download')}</Button> : null) },
          ]}
        />
      </Stack>
    </Card>
  );
}
