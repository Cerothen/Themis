import { ActionIcon, Button, Group, PasswordInput, Stack, Table, Text, TextInput, CopyButton, Alert, Code } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { IconTrash } from '@tabler/icons-react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { useConfirm } from '../kit/KtConfirm';
import { useFormat } from '../lib/format';

/** Sign-in sessions: see where you are signed in and sign a session out. */
export function SessionsTab() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['my-sessions'], queryFn: () => unwrap(api.GET('/api/v1/me/sessions')) });
  const out = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE('/api/v1/me/sessions/{id}', { params: { path: { id } } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['my-sessions'] }),
  });
  const rows = q.data ?? [];
  return (
    <Table striped withTableBorder>
      <Table.Thead>
        <Table.Tr>
          <Table.Th>{t('sec.sessionDevice')}</Table.Th>
          <Table.Th>{t('sec.sessionAddress')}</Table.Th>
          <Table.Th>{t('sec.sessionLastSeen')}</Table.Th>
          <Table.Th />
        </Table.Tr>
      </Table.Thead>
      <Table.Tbody>
        {rows.map((s) => (
          <Table.Tr key={s.id}>
            <Table.Td>
              <Text size="sm">{s.userAgent || '–'}</Text>
              {s.current && <Text size="xs" c="dimmed">{t('sec.thisSession')}</Text>}
            </Table.Td>
            <Table.Td><Text size="sm">{s.address}</Text></Table.Td>
            <Table.Td><Text size="sm">{fmt.relative(s.lastSeenAt)}</Text></Table.Td>
            <Table.Td>
              {!s.current && (
                <Button size="compact-sm" variant="light" color="red" onClick={async () => { if (await confirm({ title: t('sec.signOutTitle'), body: t('sec.signOutBody'), confirmLabel: t('sec.signOut'), danger: true })) out.mutate(s.id); }}>
                  {t('sec.signOut')}
                </Button>
              )}
            </Table.Td>
          </Table.Tr>
        ))}
      </Table.Tbody>
    </Table>
  );
}

/** Personal access tokens for scripts. The secret is shown once. */
export function TokensTab() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ['my-tokens'], queryFn: () => unwrap(api.GET('/api/v1/me/tokens')) });
  const [name, setName] = useState('');
  const [secret, setSecret] = useState<string | null>(null);
  const create = useMutation({
    mutationFn: () => unwrap(api.POST('/api/v1/me/tokens', { body: { name, permissions: [] } })),
    onSuccess: (r) => {
      setSecret(r.token);
      setName('');
      void qc.invalidateQueries({ queryKey: ['my-tokens'] });
    },
    onError: () => notifications.show({ message: t('errors.unknown'), color: 'red' }),
  });
  const revoke = useMutation({
    mutationFn: (id: string) => unwrap(api.DELETE('/api/v1/me/tokens/{id}', { params: { path: { id } } })),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ['my-tokens'] }),
  });
  return (
    <Stack>
      <Text size="sm" c="dimmed">{t('sec.tokensHint')}</Text>
      <Group align="flex-end">
        <TextInput label={t('sec.tokenName')} value={name} onChange={(e) => setName(e.currentTarget.value)} style={{ flex: 1 }} />
        <Button disabled={!name.trim()} loading={create.isPending} onClick={() => create.mutate()}>{t('sec.createToken')}</Button>
      </Group>
      {secret && (
        <Alert color="green" title={t('sec.tokenShownOnce')}>
          <Group gap="xs"><Code style={{ wordBreak: 'break-all' }}>{secret}</Code><CopyButton value={secret}>{({ copy }) => <Button size="compact-xs" variant="light" onClick={copy}>{t('sec.copy')}</Button>}</CopyButton></Group>
        </Alert>
      )}
      <Table striped withTableBorder>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>{t('sec.tokenName')}</Table.Th>
            <Table.Th>{t('sec.tokenCreated')}</Table.Th>
            <Table.Th>{t('sec.tokenLastUsed')}</Table.Th>
            <Table.Th />
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {(q.data ?? []).map((k) => (
            <Table.Tr key={k.id}>
              <Table.Td>{k.name}</Table.Td>
              <Table.Td>{fmt.date(k.createdAt)}</Table.Td>
              <Table.Td>{k.lastUsedAt ? fmt.relative(k.lastUsedAt) : t('sec.never')}</Table.Td>
              <Table.Td>
                <ActionIcon variant="subtle" color="red" aria-label={t('sec.revoke')} onClick={async () => { if (await confirm({ title: t('sec.revokeTitle', { name: k.name }), body: t('sec.revokeBody'), confirmLabel: t('sec.revoke'), danger: true })) revoke.mutate(k.id); }}>
                  <IconTrash size={16} />
                </ActionIcon>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Stack>
  );
}

/** Change your own password. */
export function PasswordForm() {
  const { t } = useTranslation();
  const [cur, setCur] = useState('');
  const [next, setNext] = useState('');
  const [again, setAgain] = useState('');
  const save = useMutation({
    mutationFn: () => unwrap(api.PUT('/api/v1/me/password', { body: { current: cur, new: next } })),
    onSuccess: () => {
      setCur('');
      setNext('');
      setAgain('');
      notifications.show({ message: t('common.saved'), color: 'green' });
    },
    onError: () => notifications.show({ message: t('errors.bad_login'), color: 'red' }),
  });
  return (
    <Stack maw={420}>
      <PasswordInput label={t('sec.currentPassword')} value={cur} onChange={(e) => setCur(e.currentTarget.value)} autoComplete="current-password" />
      <PasswordInput label={t('sec.newPassword')} value={next} onChange={(e) => setNext(e.currentTarget.value)} autoComplete="new-password" />
      <PasswordInput label={t('sec.repeatPassword')} value={again} onChange={(e) => setAgain(e.currentTarget.value)} autoComplete="new-password" error={again && again !== next ? t('sec.noMatch') : undefined} />
      <Group justify="flex-end">
        <Button disabled={!cur || !next || next !== again} loading={save.isPending} onClick={() => save.mutate()}>{t('sec.changePassword')}</Button>
      </Group>
    </Stack>
  );
}
