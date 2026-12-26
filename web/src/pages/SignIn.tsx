import { Alert, Badge, Button, Group, PasswordInput, SimpleGrid, Stack, Switch, Text } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { KtCommandBlock } from '../kit/KtCommandBlock';
import { KtFieldset } from '../kit/KtFieldset';
import { info } from '../help/help';
import { KtTagsInput, KtTextInput } from '../kit/KtInput';
import { rules } from '../lib/validate';
import { problemsOf, problemText } from '../lib/problems';

type Settings = Schemas['SignInSettings'];
const KEY = ['sign-in-settings'];

/** A block of settings that saves by itself and marks the fields a save was refused for. */
function useBlock<T extends object>(loaded: T, put: (v: T) => Promise<Settings>) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [v, setV] = useState(loaded);
  useEffect(() => setV(loaded), [loaded]);
  const save = useMutation({
    mutationFn: put,
    onSuccess: (r) => { qc.setQueryData(KEY, r); void qc.invalidateQueries({ queryKey: ['auth-config'] }); notifications.show({ message: t('common.saved'), color: 'green' }); },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  const wrong = problemsOf(save.error);
  const set = <K extends keyof T>(k: K, x: T[K]) => { setV((o) => ({ ...o, [k]: x })); save.reset(); };
  const error = (k: keyof T & string) => { const p = wrong.find((x) => x.path === k); return p && problemText(p.code); };
  return { v, set, error, save, dirty: JSON.stringify(v) !== JSON.stringify(loaded) };
}

function Locked() {
  const { t } = useTranslation();
  return <Alert color="blue" variant="light">{t('sso.locked')}</Alert>;
}

/** Only one of the two can be on; the server turns the other one off. */
function OtherOff({ name }: { name: string }) {
  const { t } = useTranslation();
  return <Alert color="yellow">{t('sso.otherOff', { name })}</Alert>;
}

const OIDC_RULES = { issuer: rules.url, clientId: rules.word, groupsClaim: rules.word, usernameClaim: rules.word, emailClaim: rules.word, buttonLabel: rules.any };

const oidcWrong = (v: Settings['oidc']) => (Object.keys(OIDC_RULES) as (keyof typeof OIDC_RULES)[]).some((k) => OIDC_RULES[k](v[k]))
  || (v.enabled && (!v.issuer.trim() || !v.clientId.trim())) || (v.allowedEmailDomains ?? []).some((x) => rules.emailDomain(x)) || (v.scopes ?? []).some((x) => rules.word(x));
const HEADERS = ['userHeader', 'nameHeader', 'emailHeader', 'groupsHeader'] as const;
const forwardWrong = (v: Settings['forwardAuth']) => HEADERS.some((k) => rules.headerName(v[k])) || (v.trustedProxies ?? []).some((x) => rules.address(x));

function Oidc({ s }: { s: Settings }) {
  const { t, i18n } = useTranslation();
  const ro = s.oidcLocked;
  const { v, set, error, save, dirty } = useBlock(s.oidc, (b) => unwrap(api.PUT('/api/v1/settings/sign-in/oidc', { body: b })));
  const test = useMutation({ mutationFn: () => unwrap(api.POST('/api/v1/settings/sign-in/oidc/test', { body: v })), onError: (e) => notifications.show({ message: errorText(e), color: 'red' }) });
  const state = !s.oidc.enabled ? null : s.oidcProblem ? <Badge color="red">{t('sso.broken')}</Badge> : <Badge color="green">{t('sso.working')}</Badge>;
  const text = (k: 'issuer' | 'clientId' | 'groupsClaim' | 'usernameClaim' | 'emailClaim' | 'buttonLabel', hint?: string, placeholder?: string) => (
    <KtTextInput rule={OIDC_RULES[k]} {...(i18n.exists(`info.${k}`) ? info(k, t(`sso.${k}`)) : { label: t(`sso.${k}`) })} description={hint} placeholder={placeholder} value={v[k]} disabled={ro} error={error(k)} onChange={(e) => set(k, e.currentTarget.value)} />
  );
  const flag = (k: 'autoCreateUsers' | 'linkByEmail' | 'endSessionLogout') => (
    <Switch label={t(`sso.${k}`)} description={t(`sso.${k}Hint`)} checked={v[k]} disabled={ro} onChange={(e) => set(k, e.currentTarget.checked)} />
  );
  return (
    <>
      <Group justify="space-between">
        <Switch label={t('sso.oidcOn')} checked={v.enabled} disabled={ro} onChange={(e) => set('enabled', e.currentTarget.checked)} />
        {state}
      </Group>
      <Text size="sm" c="dimmed">{t('sso.oidcHint')}</Text>
      {v.enabled && s.forwardAuth.enabled && <OtherOff name={t('sso.forward')} />}
      {ro && <Locked />}
      {s.oidcProblem && <Alert color="red" title={t('sso.broken')}>{s.oidcProblem}</Alert>}
      <div>
        <Text size="sm" fw={500}>{t('sso.redirect')}</Text>
        <Text size="xs" c="dimmed" mb={4}>{t('sso.redirectHint')}</Text>
        <KtCommandBlock command={s.redirectUrl} />
      </div>
      {text('issuer', t('sso.issuerHint'), 'https://auth.example.com')}
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {text('clientId')}
        <PasswordInput {...info('clientSecret', t('sso.clientSecret'))} autoComplete="new-password" placeholder={v.hasSecret ? t('f.passwordKept') : ''} value={v.clientSecret ?? ''} disabled={ro} error={error('clientSecret')} onChange={(e) => set('clientSecret', e.currentTarget.value || undefined)} />
      </SimpleGrid>
      <KtFieldset legend={t('sso.accounts')}>
        {flag('autoCreateUsers')}
        {flag('linkByEmail')}
        <KtTagsInput rule={rules.emailDomain} label={t('sso.domains')} description={t('sso.domainsHint')} value={v.allowedEmailDomains ?? []} disabled={ro} onChange={(x) => set('allowedEmailDomains', x)} />
        {flag('endSessionLogout')}
        {text('buttonLabel')}
      </KtFieldset>
      <KtFieldset legend={t('sso.claims')}>
        <Text size="xs" c="dimmed">{t('sso.claimsHint')}</Text>
        <KtTagsInput rule={rules.word} {...info('scopes', t('sso.scopes'))} value={v.scopes ?? []} disabled={ro} onChange={(x) => set('scopes', x)} />
        <SimpleGrid cols={{ base: 1, sm: 3 }}>{text('groupsClaim')}{text('usernameClaim')}{text('emailClaim')}</SimpleGrid>
      </KtFieldset>
      {test.data && <Alert color={test.data.ok ? 'green' : 'red'}>{test.data.ok ? t('sso.testOk') : test.data.problem}</Alert>}
      <Group justify="flex-end">
        <Button variant="light" loading={test.isPending} disabled={oidcWrong(v)} onClick={() => test.mutate()}>{t('sso.test')}</Button>
        {!ro && <Button loading={save.isPending} disabled={!dirty || oidcWrong(v)} onClick={() => save.mutate(v)}>{t('common.save')}</Button>}
      </Group>
    </>
  );
}

function ForwardAuth({ s }: { s: Settings }) {
  const { t } = useTranslation();
  const ro = s.forwardLocked;
  const { v, set, error, save, dirty } = useBlock(s.forwardAuth, (b) => unwrap(api.PUT('/api/v1/settings/sign-in/forward-auth', { body: b })));
  return (
    <>
      <Switch label={t('sso.forwardOn')} checked={v.enabled} disabled={ro} onChange={(e) => set('enabled', e.currentTarget.checked)} />
      <Text size="sm" c="dimmed">{t('sso.forwardHint')}</Text>
      {v.enabled && s.oidc.enabled && <OtherOff name={t('sso.oidc')} />}
      {ro && <Locked />}
      <KtTagsInput rule={rules.address} label={t('sso.proxies')} description={t('sso.proxiesHint')} placeholder="10.0.0.5" value={v.trustedProxies ?? []} disabled={ro} error={error('trustedProxies')} onChange={(x) => set('trustedProxies', x)} />
      {(s.serverProxies ?? []).length > 0 && <Text size="xs" c="dimmed">{t('sso.serverProxies', { list: s.serverProxies!.join(', ') })}</Text>}
      {v.enabled && <Alert color="yellow" variant="light">{t('sso.proxyWarning')}</Alert>}
      <SimpleGrid cols={{ base: 1, sm: 2 }}>
        {HEADERS.map((k) => <KtTextInput key={k} rule={rules.headerName} {...info('proxyHeader', t(`sso.${k}`))} value={v[k]} disabled={ro} error={error(k)} onChange={(e) => set(k, e.currentTarget.value)} />)}
      </SimpleGrid>
      {!ro && <Group justify="flex-end"><Button loading={save.isPending} disabled={!dirty || forwardWrong(v)} onClick={() => save.mutate(v)}>{t('common.save')}</Button></Group>}
    </>
  );
}

/** Settings > Sign-in: single sign-on and forward auth, for administrators. */
export function SignInSettings() {
  const { t } = useTranslation();
  const q = useQuery({ queryKey: KEY, queryFn: () => unwrap(api.GET('/api/v1/settings/sign-in')) });
  if (q.error) return <Alert color="red">{errorText(q.error)}</Alert>;
  if (!q.data) return null;
  return (
    <Stack>
      <KtFieldset legend={t('sso.oidc')}><Oidc s={q.data} /></KtFieldset>
      <KtFieldset legend={t('sso.forward')}><ForwardAuth s={q.data} /></KtFieldset>
    </Stack>
  );
}
