import { Alert, Anchor, Button, Code, Group, Modal, Stack, Table, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState, type SyntheticEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useCan } from '../api/hooks';
import { info } from '../help/help';
import { KtCommandBlock } from '../kit/KtCommandBlock';
import { KtFieldset } from '../kit/KtFieldset';
import { KtPasswordInput, KtTextInput } from '../kit/KtInput';
import { APP_ID, colons, useAppId } from '../lib/appId';
import { useFormat } from '../lib/format';
import { rules } from '../lib/validate';

const GOOGLE = 'https://developer.android.com/developer-verification';
const failed = (e: unknown) => notifications.show({ message: errorText(e), color: 'red' });
/** In the address while a person is at their identity provider: 'new', or the UUID to go back to. */
const PENDING = 'appName';

/** The UUID is typed by hand, so that nobody changes it in passing. The server compares it as well. */
function Change({ app, back, onClose }: { app: Schemas['AppID']; back?: Schemas['AppidName']; onClose: () => void }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [typed, setTyped] = useState('');
  const [password, setPassword] = useState('');
  const right = typed.trim().toLowerCase() === app.uuid;
  const go = useMutation({
    mutationFn: async () => {
      if (!app.confirmed && app.confirm === 'password') await unwrap(api.POST('/api/v1/me/confirm', { body: { password } }));
      return unwrap(api.POST('/api/v1/app-id', { body: { uuid: typed.trim().toLowerCase(), back: back?.uuid } }));
    },
    onSuccess: (r) => {
      qc.setQueryData(APP_ID, r);
      for (const k of ['agents', 'signing-key']) void qc.invalidateQueries({ queryKey: [k] });
      notifications.show({ message: t('ops.nameChanged'), color: 'green' });
      onClose();
    },
    onError: (e) => { setPassword(''); failed(e); void qc.invalidateQueries({ queryKey: APP_ID }); },
  });
  const signIn = () => {
    const here = new URL(location.href);
    here.searchParams.set(PENDING, back?.uuid ?? 'new');
    location.assign(`/api/v1/auth/oidc/start?confirm=true&returnTo=${encodeURIComponent(here.pathname + here.search)}`);
  };
  const typedOnly = (e: SyntheticEvent) => { e.preventDefault(); notifications.show({ message: t('ops.typeIt'), color: 'yellow' }); };
  const elsewhere = !app.confirmed && app.confirm === 'oidc';
  return (
    <Modal opened onClose={onClose} title={t(back ? 'ops.nameBack' : 'ops.nameNew')} size="lg">
      <form onSubmit={(e) => { e.preventDefault(); go.mutate(); }}>
        <Stack>
          <Alert color="red" title={t('ops.nameBad')}>
            <Stack gap="xs">
              <Text size="sm">{t('ops.nameBadText')}</Text>
              <Text size="sm">{t('ops.nameBadDevices', { count: app.devices })}</Text>
            </Stack>
          </Alert>
          {back && <Text size="sm">{t('ops.nameBackTo')} <Code>{back.packageName}</Code></Text>}
          {elsewhere ? (
            <Stack gap="xs" align="flex-start">
              <Text size="sm">{t('ops.signInAgain')}</Text>
              <Button onClick={signIn}>{t('ops.signInAgainButton')}</Button>
            </Stack>
          ) : (
            <>
              <div>
                <Text size="sm">{t('ops.nameNow')}</Text>
                <Text ff="monospace" fw={600} style={{ wordBreak: 'break-all' }}>{app.uuid}</Text>
              </div>
              <KtTextInput
                rule={(v) => rules.uuid(v) || (v.trim().toLowerCase() === app.uuid ? '' : 'uuid_other')} {...info('appUuid', t('ops.typeUuid'))} data-autofocus
                autoComplete="off" autoCorrect="off" spellCheck={false} styles={{ input: { fontFamily: 'monospace' } }}
                value={typed} onChange={(e) => setTyped(e.currentTarget.value)} onPaste={typedOnly} onDrop={typedOnly}
              />
              {!app.confirmed && app.confirm === 'password' && <KtPasswordInput rule={rules.any} label={t('step.confirm')} autoComplete="current-password" value={password} onChange={(e) => setPassword(e.currentTarget.value)} />}
              <Group justify="flex-end">
                <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
                <Button type="submit" color="red" loading={go.isPending} disabled={!right || (!app.confirmed && app.confirm === 'password' && !password)}>{t(back ? 'ops.nameBack' : 'ops.nameNew')}</Button>
              </Group>
            </>
          )}
        </Stack>
      </form>
    </Modal>
  );
}

/** Settings > Agents: what Android and Google call the app of this server. */
export function AppName() {
  const { t } = useTranslation();
  const fmt = useFormat();
  const admin = useCan()('admin');
  const app = useAppId().data;
  const [change, setChange] = useState<string | null>(null);
  // Back from the identity provider.
  useEffect(() => {
    const here = new URL(location.href);
    const pending = here.searchParams.get(PENDING);
    const how = here.searchParams.get('confirm');
    if (!pending) return;
    here.searchParams.delete(PENDING);
    here.searchParams.delete('confirm');
    history.replaceState(history.state, '', here);
    if (how === 'done') setChange(pending);
    else notifications.show({ message: t(how === 'not_fresh' ? 'ops.signInNotFresh' : 'ops.signInFailed'), color: 'red', autoClose: 20_000 });
  }, [t]);
  if (!app) return null;
  const former = [...(app.former ?? [])].reverse();
  const back = former.find((f) => f.uuid === change);
  return (
    <KtFieldset legend={t('ops.name')}>
      <Text size="sm" c="dimmed">{t('ops.nameHint')}</Text>
      <div>
        <Text size="sm" fw={500}>{t('ops.nameApp')}</Text>
        <KtCommandBlock command={app.packageName} />
      </div>
      <div>
        <Text size="sm" fw={500}>{t('ops.fingerprint')}</Text>
        <KtCommandBlock command={colons(app.fingerprint)} />
      </div>
      <Text size="sm">{t('ops.nameGoogle')} <Anchor size="sm" href={GOOGLE} target="_blank" rel="noreferrer">{t('ops.nameGoogleLink')}</Anchor></Text>
      <Text size="xs" c="dimmed">{`${t('ops.nameUuid')}: `}<Code>{app.uuid}</Code></Text>
      {app.foreign > 0 && <Alert color="orange">{t('ops.nameForeign', { count: app.foreign })}</Alert>}
      {app.onFormer > 0 && <Alert color="blue">{t('ops.nameOnFormer', { count: app.onFormer })}</Alert>}
      {former.length > 0 && (
        <Stack gap={4}>
          <Text size="sm" fw={500}>{t('ops.nameFormer')}</Text>
          <Table>
            <Table.Tbody>
              {former.map((f) => (
                <Table.Tr key={f.uuid}>
                  <Table.Td><Code style={{ wordBreak: 'break-all' }}>{f.packageName}</Code></Table.Td>
                  <Table.Td><Text size="xs" c="dimmed">{fmt.date(f.since)}</Text></Table.Td>
                  {admin && <Table.Td><Button size="compact-xs" variant="subtle" color="red" onClick={() => setChange(f.uuid)}>{t('ops.nameBack')}</Button></Table.Td>}
                </Table.Tr>
              ))}
            </Table.Tbody>
          </Table>
        </Stack>
      )}
      {admin && <Group><Button variant="subtle" color="red" size="xs" onClick={() => setChange('new')}>{t('ops.nameNew')}</Button></Group>}
      {change && (change === 'new' || back) && <Change app={app} back={back} onClose={() => setChange(null)} />}
    </KtFieldset>
  );
}
