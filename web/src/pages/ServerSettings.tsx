import { Alert, Button, Card, Group, NumberInput, Stack, Switch, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { info } from '../help/help';
import { KtTextInput } from '../kit/KtInput';
import { rules } from '../lib/validate';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { useFormat } from '../lib/format';
import { BackupsCard, HealthCard } from './ServerOps';

type Settings = Schemas['ServerSettings'];

function ServerCard() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['server-settings'], queryFn: () => unwrap(api.GET('/api/v1/settings/server')) });
  const [s, setS] = useState<Settings | null>(null);
  useEffect(() => { if (q.data && !s) setS(q.data); }, [q.data, s]);
  const save = useMutation({
    mutationFn: (b: Settings) => unwrap(api.PUT('/api/v1/settings/server', { body: b })),
    onSuccess: (r) => { qc.setQueryData(['server-settings'], r); notifications.show({ message: t('common.saved'), color: 'green' }); },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  if (!s) return null;
  return (
    <Card withBorder>
      <Stack>
        <KtFieldset legend={t('f.editLocks')}>
          <NumberInput {...info('editLockMinutes', t('f.editLockMinutes'))} min={1} max={120} value={s.editLockMinutes} onChange={(v) => setS({ ...s, editLockMinutes: Number(v) || 10 })} allowDecimal={false} />
        </KtFieldset>
        <KtFieldset legend={t('f.antiLockout')}>
          <Text size="xs" c="dimmed">{t('f.antiLockoutHint')}</Text>
          <NumberInput label={t('f.expireDays')} description={t('f.zeroNever')} min={0} max={3650} value={s.lockout.expireDays} onChange={(v) => setS({ ...s, lockout: { ...s.lockout, expireDays: Number(v) || 0 } })} allowDecimal={false} />
          <Switch {...info('wipeOnExpiry', t('f.wipeOnExpiry'))} checked={s.lockout.wipeOnExpiry} onChange={(e) => setS({ ...s, lockout: { ...s.lockout, wipeOnExpiry: e.currentTarget.checked } })} />
          <KtTextInput rule={rules.host} {...info('ntpServer', t('f.ntpServer'))} value={s.lockout.ntpServer} onChange={(e) => setS({ ...s, lockout: { ...s.lockout, ntpServer: e.currentTarget.value } })} />
        </KtFieldset>
        <Group justify="flex-end"><Button loading={save.isPending} disabled={!!rules.host(s.lockout.ntpServer)} onClick={() => save.mutate(s)}>{t('common.save')}</Button></Group>
      </Stack>
    </Card>
  );
}

function RetentionCard() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['retention'], queryFn: () => unwrap(api.GET('/api/v1/retention')) });
  const confirm = useConfirm();
  const set = useMutation({
    mutationFn: async ({ kind, days }: { kind: string; days: number }) => {
      const put = (ok: boolean) => unwrap(api.PUT('/api/v1/retention/{kind}', { params: { path: { kind }, query: { confirm: ok } }, body: { days } }));
      const r = await put(false);
      if (!r.needsConfirm) return true;
      if (!(await confirm({ title: t('f.shortenTitle'), body: t('f.shortenBody', { n: r.wouldDelete }), confirmLabel: t('common.delete'), danger: true }))) return false;
      await put(true);
      return true;
    },
    onSuccess: (done) => { void qc.invalidateQueries({ queryKey: ['retention'] }); if (done) notifications.show({ message: t('common.saved'), color: 'green' }); },
  });
  const [edit, setEdit] = useState<Record<string, number>>({});
  return (
    <Card withBorder>
      <Text size="xs" c="dimmed" mb="xs">{t('f.retentionHint')}</Text>
      <KtDataTable
        rows={q.data ?? []}
        id={(r) => r.kind}
        loading={q.isLoading}
        columns={[
          { key: 'name', title: t('f.dataKind'), card: 'title', value: (r) => t(`ret.${r.kind}`) },
          {
            key: 'days', title: t('f.keepDays'), card: 'kv', sortable: false, value: (r) => r.days,
            render: (r) => (
              <Group gap="xs" wrap="nowrap">
                <NumberInput aria-label={`${t(`ret.${r.kind}`)}: ${t('f.keepDays')}`} w={110} min={0} max={3650} allowDecimal={false} value={edit[r.kind] ?? r.days} onChange={(v) => setEdit({ ...edit, [r.kind]: Number(v) || 0 })} />
                <Button size="compact-sm" variant="light" disabled={edit[r.kind] === undefined || edit[r.kind] === r.days} onClick={() => set.mutate({ kind: r.kind, days: edit[r.kind] })}>{t('common.save')}</Button>
              </Group>
            ),
          },
        ]}
      />
    </Card>
  );
}

function CaCard() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['ca'], queryFn: () => unwrap(api.GET('/api/v1/ca')) });
  const rotate = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/ca/rotate')),
    onSuccess: () => { void qc.invalidateQueries({ queryKey: ['ca'] }); notifications.show({ message: t('f.caRotated'), color: 'green' }); },
  });
  const ca = q.data;
  if (!ca) return null;
  const rows: [string, string][] = [[t('f.caName'), ca.name], [t('f.fingerprint'), ca.fingerprint], [t('f.validFrom'), fmt.date(ca.notBefore)], [t('f.validUntil'), fmt.date(ca.notAfter)], [t('f.nextRotation'), fmt.date(ca.nextRotation)], [t('f.certsIssued'), String(ca.issued)], [t('f.certsRevoked'), String(ca.revoked)]];
  return (
    <Card withBorder>
      <Stack>
        {ca.allowUntrusted && <Alert color="yellow">{t('f.untrustedWarning')}</Alert>}
        {rows.map(([k, v]) => (
          <Group key={k} gap="xs" wrap="nowrap" align="flex-start"><Text size="sm" c="dimmed" w={140}>{k}</Text><Text size="sm" style={{ wordBreak: 'break-all' }}>{v}</Text></Group>
        ))}
        <Group>
          <Button component="a" href="/api/v1/ca/certificate" variant="light">{t('f.downloadCa')}</Button>
          <Button variant="light" color="orange" loading={rotate.isPending} onClick={async () => { if (await confirm({ title: t('f.rotateCaTitle'), body: t('f.rotateCaBody'), confirmLabel: t('f.rotateCa'), danger: true })) rotate.mutate(); }}>{t('f.rotateCa')}</Button>
        </Group>
      </Stack>
    </Card>
  );
}

/** Settings > Server: edit locks, anti-lockout, retention and the certificate authority. */
export function ServerSettings() {
  const { t } = useTranslation();
  return (
    <Stack>
      <KtFieldset legend={t('ops.health')}><HealthCard /></KtFieldset>
      <ServerCard />
      <KtFieldset legend={t('ops.backups')}><BackupsCard /></KtFieldset>
      <KtFieldset legend={t('f.retention')}><RetentionCard /></KtFieldset>
      <KtFieldset legend={t('f.certAuthority')}><CaCard /></KtFieldset>
    </Stack>
  );
}
