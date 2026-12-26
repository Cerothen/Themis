import { Alert, Anchor, Badge, Button, Card, Code, FileInput, Group, PasswordInput, Select, Stack, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { info } from '../help/help';
import { KtTextInput } from '../kit/KtInput';
import { needed, rules } from '../lib/validate';
import { useConfirm } from '../kit/KtConfirm';
import { KtDataTable } from '../kit/KtDataTable';
import { KtFieldset } from '../kit/KtFieldset';
import { useFormat } from '../lib/format';
import { compareVersions } from '../lib/versions';
import { AppName } from './AppName';

/** These carry their version inside. */
const VERSIONED = ['android', 'windows'];
const OSES = ['android', 'windows', 'macos', 'ios'] as const;

type Package = Schemas['AgentsPackage'];
const named = (p: Package) => (p.debug ? `${p.name} (DEBUG)` : p.name);
/** Which of two packages of a system is newer: by version, and by upload when that is the same. */
const newer = (a: Package, b: Package) => (compareVersions(a.version, b.version) || a.createdAt.localeCompare(b.createdAt)) > 0;

/** The key every app is signed with: the server's own, or one a parent provides. */
function SigningCard() {
  const { t } = useTranslation();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['signing-key'], queryFn: () => unwrap(api.GET('/api/v1/signing-key')) });
  const [file, setFile] = useState<File | null>(null);
  const [password, setPassword] = useState('');
  const change = useMutation({
    mutationFn: (own: boolean) => {
      if (!own) return unwrap(api.POST('/api/v1/signing-key/new'));
      const form = new FormData();
      form.set('file', file!);
      form.set('password', password);
      return unwrap(api.PUT('/api/v1/signing-key', { body: form as never, bodySerializer: (b) => b as unknown as FormData }));
    },
    onSuccess: (r) => {
      setFile(null);
      setPassword('');
      qc.setQueryData(['signing-key'], r);
      void qc.invalidateQueries({ queryKey: ['agents'] });
      notifications.show({ message: t('common.saved'), color: 'green' });
    },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const admin = useCan()('admin');
  const k = q.data;
  if (!k) return null;
  const ask = async (own: boolean) => {
    if (await confirm({ title: t('ops.changeKey'), body: t('ops.changeKeyBody'), confirmLabel: t('ops.change'), danger: true })) change.mutate(own);
  };
  return (
    <KtFieldset legend={t('ops.signing')}>
      <Text size="sm" c="dimmed">{t('ops.signingHint')}</Text>
      <Group gap="xs">
        <Badge variant="light">{k.provided ? t('ops.keyOwn') : t('ops.keyServer')}</Badge>
        <Text size="sm">{`${k.subject} · ${k.algorithm}`}</Text>
      </Group>
      <Text size="xs" c="dimmed">{t('ops.fingerprint')} <Code style={{ wordBreak: 'break-all' }}>{k.fingerprint}</Code></Text>
      {k.former > 0 && <Text size="xs" c="dimmed">{t('ops.formerKeys', { count: k.former })}</Text>}
      {k.others > 0 && <Alert color="orange">{t('ops.otherKey', { count: k.others })}</Alert>}
      {admin && (
        <Group align="flex-start" className="kt-row">
          <FileInput label={t('ops.ownKey')} description={t('ops.ownKeyHint')} value={file} onChange={setFile} style={{ flex: 1, minWidth: 220 }} />
          <PasswordInput {...info('keyPassword', t('ops.keyPassword'))} autoComplete="off" value={password} onChange={(e) => setPassword(e.currentTarget.value)} style={{ minWidth: 180 }} />
          <Button disabled={!file} loading={change.isPending} onClick={() => void ask(true)}>{t('ops.ownKey')}</Button>
        </Group>
      )}
      <Group>
        <Button variant="default" size="xs" component="a" href="/api/v1/signing-key/certificate">{t('ops.certificate')}</Button>
        {admin && <Button variant="subtle" color="red" size="xs" onClick={() => void ask(false)}>{t('ops.newKey')}</Button>}
      </Group>
    </KtFieldset>
  );
}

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
  /** Most file names say which system they are for. */
  const choose = (f: File | null) => {
    setFile(f);
    const of = f && (/\.apk$/i.test(f.name) ? 'android' : /\.exe$|windows.*\.zip$/i.test(f.name) ? 'windows' : undefined);
    if (of) setOs(of);
  };
  const upload = useMutation({
    mutationFn: () => {
      const form = new FormData();
      form.set('os', os);
      if (!VERSIONED.includes(os)) form.set('version', version);
      form.set('file', file!);
      // openapi-fetch sends a FormData body as multipart.
      return unwrap(api.POST('/api/v1/agents', { body: form as never, bodySerializer: (b) => b as unknown as FormData }));
    },
    onSuccess: async (added) => {
      const before = (q.data ?? []).find((r) => r.os === added.os && r.isDefault);
      setFile(null);
      setVersion('');
      reload();
      notifications.show({ message: t('common.saved'), color: 'green' });
      // The first package of a system is its default already.
      if (added.isDefault || !before || !newer(added, before)) return;
      if (await confirm({ title: t('ops.newDefaultTitle', { version: added.version }), body: t('ops.newDefaultBody', { version: added.version, old: before.version, system: t(`os.${added.os as (typeof OSES)[number]}`) }), confirmLabel: t('ops.makeDefault'), cancelLabel: t('ops.keepDefault', { version: before.version }) })) setDefault.mutate(added.id);
    },
    onError: failed,
  });
  const setDefault = useMutation({ mutationFn: (id: string) => unwrap(api.PUT('/api/v1/agents/{id}/default', { params: { path: { id } } })), onSuccess: reload, onError: failed });
  const drop = useMutation({
    mutationFn: async (rows: Package[]) => { for (const { id } of rows) await unwrap(api.DELETE('/api/v1/agents/{id}', { params: { path: { id } } })); },
    onSuccess: () => notifications.show({ message: t('f.deleted'), color: 'green' }),
    onError: failed,
    // Those before a failed one are gone.
    onSettled: reload,
  });
  const remove = async (rows: Package[]) => {
    const list = rows.map((r) => ({ id: r.id, label: [t(`os.${r.os as (typeof OSES)[number]}`), r.version, named(r)].join(' · ') }));
    if (await confirm({ title: t('ops.deletePackages', { count: rows.length }), list, listTitle: t('ops.packages'), confirmLabel: t('common.delete'), danger: true })) drop.mutate(rows);
  };
  const all = q.data ?? [];
  const newest = new Set(OSES.flatMap((o) => all.filter((r) => r.os === o).reduce<Package[]>((top, r) => (!top[0] || newer(r, top[0]) ? [r] : top), []).map((r) => r.id)));
  return (
    <Stack>
      <KtFieldset legend={t('ops.upload')}>
        <Group align="flex-start" className="kt-row">
          <Select label={t('ops.system')} allowDeselect={false} data={OSES.map((o) => ({ value: o, label: t(`os.${o}`) }))} value={os} onChange={(v) => v && setOs(v)} />
          {!VERSIONED.includes(os) && <KtTextInput rule={rules.version} {...info('agentVersion', t('ops.version'))} value={version} onChange={(e) => setVersion(e.currentTarget.value)} />}
          <FileInput {...info('agentFile', t('ops.file'))} value={file} onChange={choose} style={{ flex: 1, minWidth: 200 }} />
          <Button disabled={!file || (!VERSIONED.includes(os) && !!needed(rules.version)(version))} loading={upload.isPending} onClick={() => upload.mutate()}>{t('ops.upload')}</Button>
        </Group>
        <Text size="xs" c="dimmed">{t('ops.downloadAt')} <Anchor href="/app" size="xs">{`${location.origin}/app`}</Anchor></Text>
      </KtFieldset>
      <Card withBorder>
        <KtDataTable
          rows={all}
          startSort={{ key: 'createdAt', direction: 'desc' }}
          rowLook={(r) => ({ bold: newest.has(r.id), highlight: r.isDefault })}
          // What devices get stays when all rows are ticked.
          fixed={(r) => r.isDefault}
          onBulkDelete={(rows) => void remove(rows)}
          id={(r) => r.id}
          loading={q.isLoading}
          columns={[
            { key: 'name', title: t('f.name'), card: 'title', value: named },
            { key: 'os', title: t('ops.system'), card: 'kv', filter: 'select', value: (r) => t(`os.${r.os as (typeof OSES)[number]}`) },
            { key: 'version', title: t('ops.version'), card: 'kv', value: (r) => r.version, render: (r) => <Group component="span" gap={6} wrap="nowrap">{r.version}{newest.has(r.id) && <Badge component="span" size="xs" color="teal">{t('ops.latest')}</Badge>}</Group> },
            { key: 'createdAt', title: t('f.when'), card: 'kv', value: (r) => r.createdAt, render: (r) => fmt.dateTime(r.createdAt) },
            { key: 'isDefault', title: t('ops.served'), card: 'badge', value: (r) => (r.isDefault ? t('ops.default') : '') },
          ]}
          actions={[
            { label: t('ops.makeDefault'), hidden: (r) => r.isDefault, onClick: (r) => setDefault.mutate(r.id) },
            { label: t('common.delete'), color: 'red', onClick: (r) => void remove([r]) },
          ]}
        />
      </Card>
      <AppName />
      <SigningCard />
    </Stack>
  );
}
