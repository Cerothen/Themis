import { ActionIcon, Alert, Badge, Button, Center, Code, CopyButton, Group, PasswordInput, SimpleGrid, Stack, Table, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { IconTrash } from '@tabler/icons-react';
import { QRCodeSVG } from 'qrcode.react';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useAuthConfig } from '../api/hooks';
import { useConfirm } from '../kit/KtConfirm';
import { KtFieldset } from '../kit/KtFieldset';
import { useFormat } from '../lib/format';
import { addPasskey, passkeysWork } from '../lib/passkey';

const KEY = ['second-step'];
const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });

/** The password again, before the second step can be changed: a browser left open isn't enough. */
function Confirm({ onDone }: { onDone: () => void }) {
  const { t } = useTranslation();
  const [password, setPassword] = useState('');
  const go = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/me/confirm', { body: { password } })), onSuccess: () => { setPassword(''); onDone(); }, onError: failed });
  return (
    <form onSubmit={(e) => { e.preventDefault(); go.mutate(); }}>
      <Group align="flex-end" className="kt-row">
        <PasswordInput label={t('step.confirm')} value={password} onChange={(e) => setPassword(e.currentTarget.value)} autoComplete="current-password" style={{ flex: 1 }} />
        <Button type="submit" variant="light" disabled={!password} loading={go.isPending}>{t('step.change')}</Button>
      </Group>
    </form>
  );
}

function Codes({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  const { t } = useTranslation();
  return (
    <Alert color="green" title={t('step.codesOnce')}>
      <Stack gap="xs">
        <Text size="sm">{t('step.codesHint')}</Text>
        <SimpleGrid cols={2} spacing="xs">{codes.map((c) => <Code key={c} ta="center">{c}</Code>)}</SimpleGrid>
        <Group>
          <CopyButton value={codes.join('\n')}>{({ copy, copied }) => <Button size="compact-sm" variant="light" onClick={copy}>{copied ? t('step.copied') : t('sec.copy')}</Button>}</CopyButton>
          <Button size="compact-sm" onClick={onClose}>{t('step.codesKept')}</Button>
        </Group>
      </Stack>
    </Alert>
  );
}

function App({ s, onSaved }: { s: Schemas['AuthSecondStep']; onSaved: (codes: string[]) => void }) {
  const { t } = useTranslation();
  const confirm = useConfirm();
  const [made, setMade] = useState<{ secret: string; uri: string } | null>(null);
  const [code, setCode] = useState('');
  const start = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/me/second-step/totp')), onSuccess: setMade, onError: failed });
  const save = useMutation({
    mutationFn: () => unwrap(api.PUT('/api/v1/me/second-step/totp', { body: { code } })),
    onSuccess: (r) => { setMade(null); setCode(''); onSaved(r.recoveryCodes ?? []); },
    onError: failed,
  });
  const remove = useMutation({ mutationFn: () => unwrap(api.DELETE('/api/v1/me/second-step/totp')), onSuccess: () => onSaved([]), onError: failed });
  const off = async () => { if (await confirm({ title: t('step.appOffTitle'), body: t('step.appOffBody'), confirmLabel: t('step.remove'), danger: true })) remove.mutate(); };
  return (
    <Stack gap="xs">
      <Group justify="space-between">
        <Group gap="xs"><Text size="sm" fw={500}>{t('step.app')}</Text>{s.totp && <Badge color="green">{t('step.on')}</Badge>}</Group>
        {s.confirmed && !made && (
          <Group gap="xs">
            <Button size="compact-sm" variant="light" loading={start.isPending} onClick={() => start.mutate()}>{s.totp ? t('step.appReplace') : t('step.appAdd')}</Button>
            {s.totp && <Button size="compact-sm" variant="subtle" color="red" onClick={() => void off()}>{t('step.remove')}</Button>}
          </Group>
        )}
      </Group>
      <Text size="xs" c="dimmed">{t('step.appHint')}</Text>
      {made && (
        <form onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
          <Stack gap="xs">
            <Text size="sm">{t('step.scan')}</Text>
            <Center p="md" bg="white" style={{ borderRadius: 8 }}><QRCodeSVG value={made.uri} size={180} marginSize={0} /></Center>
            <Text size="xs" c="dimmed">{t('step.typeIt')} <Code style={{ wordBreak: 'break-all' }}>{made.secret}</Code></Text>
            <Group align="flex-end" className="kt-row">
              <TextInput label={t('step.firstCode')} inputMode="numeric" autoComplete="one-time-code" maxLength={7} value={code} onChange={(e) => setCode(e.currentTarget.value)} style={{ flex: 1 }} />
              <Button variant="default" onClick={() => { setMade(null); setCode(''); }}>{t('common.cancel')}</Button>
              <Button type="submit" disabled={code.replace(/\s/g, '').length !== 6} loading={save.isPending}>{t('step.turnOn')}</Button>
            </Group>
          </Stack>
        </form>
      )}
    </Stack>
  );
}

function Passkeys({ s, onSaved }: { s: Schemas['AuthSecondStep']; onSaved: (codes: string[]) => void }) {
  const { t } = useTranslation();
  const fmt = useFormat();
  const confirm = useConfirm();
  const here = passkeysWork(useAuthConfig().data?.passkeyHost);
  const [name, setName] = useState('');
  const keys = s.passkeys ?? [];
  const add = useMutation({ mutationFn: () => addPasskey(name.trim()), onSuccess: (codes) => { setName(''); onSaved(codes); }, onError: failed });
  const remove = useMutation({ mutationFn: (id: string) => unwrap(api.DELETE('/api/v1/me/passkeys/{id}', { params: { path: { id } } })), onSuccess: () => onSaved([]), onError: failed });
  const drop = async (k: Schemas['AuthPasskey']) => {
    if (await confirm({ title: t('step.passkeyOffTitle', { name: k.name }), body: t('step.passkeyOffBody'), confirmLabel: t('step.remove'), danger: true })) remove.mutate(k.id);
  };
  return (
    <Stack gap="xs">
      <Text size="sm" fw={500}>{t('step.passkeys')}</Text>
      <Text size="xs" c="dimmed">{t('step.passkeysHint')}</Text>
      {!here && <Text size="xs" c="dimmed">{t('step.passkeysNotHere')}</Text>}
      {s.confirmed && here && (
        <form onSubmit={(e) => { e.preventDefault(); add.mutate(); }}>
          <Group align="flex-end" className="kt-row">
            <TextInput label={t('step.passkeyName')} placeholder={t('step.passkeyExample')} maxLength={120} value={name} onChange={(e) => setName(e.currentTarget.value)} style={{ flex: 1 }} />
            <Button type="submit" variant="light" disabled={!name.trim()} loading={add.isPending}>{t('step.passkeyAdd')}</Button>
          </Group>
        </form>
      )}
      {keys.length > 0 && (
        <Table withTableBorder>
          <Table.Tbody>
            {keys.map((k) => (
              <Table.Tr key={k.id}>
                <Table.Td><Text size="sm">{k.name}</Text><Text size="xs" c="dimmed">{k.host}</Text></Table.Td>
                <Table.Td><Text size="xs" c="dimmed">{k.lastUsedAt ? `${t('sec.tokenLastUsed')}: ${fmt.relative(k.lastUsedAt)}` : `${t('sec.tokenCreated')}: ${fmt.date(k.createdAt)}`}</Text></Table.Td>
                {s.confirmed && <Table.Td w={40}><ActionIcon variant="subtle" color="red" aria-label={t('step.remove')} onClick={() => void drop(k)}><IconTrash size={16} /></ActionIcon></Table.Td>}
              </Table.Tr>
            ))}
          </Table.Tbody>
        </Table>
      )}
    </Stack>
  );
}

/** What the password alone doesn't open: an authenticator app, passkeys and recovery codes. */
export function SecondStep() {
  const { t } = useTranslation();
  const confirm = useConfirm();
  const qc = useQueryClient();
  const q = useQuery({ queryKey: KEY, queryFn: () => unwrap(api.GET('/api/v1/me/second-step')) });
  const [codes, setCodes] = useState<string[]>([]);
  const reload = () => { void qc.invalidateQueries({ queryKey: KEY }); void qc.invalidateQueries({ queryKey: ['my-sessions'] }); };
  const saved = (c: string[]) => { if (c.length) setCodes(c); reload(); };
  const renew = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/me/second-step/recovery-codes')), onSuccess: (r) => saved(r.recoveryCodes ?? []), onError: failed });
  const s = q.data;
  if (!s?.available) return null;
  const ask = async () => { if (await confirm({ title: t('step.codesNewTitle'), body: t('step.codesNewBody'), confirmLabel: t('step.codesNew') })) renew.mutate(); };
  return (
    <KtFieldset legend={t('step.title')}>
      <Text size="sm">{s.on ? t('step.isOn') : t('step.isOff')}</Text>
      {codes.length > 0 && <Codes codes={codes} onClose={() => setCodes([])} />}
      {!s.confirmed && <Confirm onDone={reload} />}
      <App s={s} onSaved={saved} />
      <Passkeys s={s} onSaved={saved} />
      {s.on && (
        <Group justify="space-between">
          <Text size="sm" c={s.recoveryCodes < 3 ? 'orange' : undefined}>{t('step.codesLeft', { count: s.recoveryCodes })}</Text>
          {s.confirmed && <Button size="compact-sm" variant="light" loading={renew.isPending} onClick={() => void ask()}>{t('step.codesNew')}</Button>}
        </Group>
      )}
    </KtFieldset>
  );
}
