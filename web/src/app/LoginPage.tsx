import { Alert, Button, Card, Center, Group, PasswordInput, Stack, Text, TextInput, Title } from '@mantine/core';
import { useQueryClient } from '@tanstack/react-query';
import { IconFingerprint } from '@tabler/icons-react';
import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { ApiError, errorText } from '../api/errors';
import { HelpLink, info } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { KtTextInput } from '../kit/KtInput';
import { rules } from '../lib/validate';
import { MIN_PASSWORD } from '../lib/password';
import { useAuthConfig } from '../api/hooks';
import { passkeysWork, signInWithPasskey } from '../lib/passkey';
import { BrandLogo, BrandName, BrandScene } from '../brand/Brand';
import { useBranding, useTitle } from './branding';

/** Sign-in, and the first-run form that creates the first administrator. */
export function LoginPage() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const cfg = useAuthConfig();
  const [username, setUsername] = useState('');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  // Single sign-on sends the browser back here with a code when it fails.
  const [err, setErr] = useState(() => {
    const code = new URLSearchParams(location.search).get('error');
    return code ? t(`login.error.${code}`, { defaultValue: t('login.error.sso') }) : '';
  });
  const [busy, setBusy] = useState(false);
  // After the password of somebody with a second step: what they can do it with.
  const [asked, setAsked] = useState<{ code: boolean; passkey: boolean } | null>(null);
  const [code, setCode] = useState('');
  const passkeys = passkeysWork(cfg.data?.passkeyHost);
  const first = cfg.data?.firstRun;

  const title = first ? t('login.firstRunTitle') : t('login.title');
  useTitle(title);
  const brand = useBranding();

  const attempt = async (go: () => Promise<unknown>) => {
    setBusy(true);
    setErr('');
    try {
      await go();
      await qc.invalidateQueries();
    } catch (x) {
      // The password is too long ago.
      if (x instanceof ApiError && x.code === 'start_again') setAsked(null);
      setErr(errorText(x));
    } finally {
      setBusy(false);
    }
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void attempt(async () => {
      if (first) await unwrap(api.POST('/api/v1/auth/first-run', { body: { username, name: name || username, password } }));
      else {
        const r = await unwrap(api.POST('/api/v1/auth/login', { body: { username, password } }));
        setPassword('');
        if (r.secondStep) setAsked(r.secondStep);
      }
    });
  };
  const withPasskey = <Button variant="light" leftSection={<IconFingerprint size={18} />} loading={busy} onClick={() => void attempt(signInWithPasskey)}>{t('step.usePasskey')}</Button>;

  if (asked) {
    return (
      <Center mih="100dvh" p="md">
        <BrandScene />
        <Card className="kt-sign-in" w={400} maw="100%" padding="xl">
          <form onSubmit={(e) => { e.preventDefault(); void attempt(() => unwrap(api.POST('/api/v1/auth/second-step', { body: { code } }))); }}>
            <Stack>
              <Title order={3}>{t('step.title')}</Title>
              {err && <Alert color="red">{err}</Alert>}
              {asked.passkey && passkeys && withPasskey}
              <TextInput label={t('step.code')} description={asked.code ? t('step.codeOrRecovery') : t('step.recoveryOnly')} value={code} onChange={(e) => setCode(e.currentTarget.value)} autoComplete="one-time-code" maxLength={40} autoFocus={!asked.passkey} data-autofocus />
              <Group justify="space-between">
                <Button variant="subtle" onClick={() => { setAsked(null); setCode(''); setErr(''); }}>{t('step.back')}</Button>
                <Button type="submit" loading={busy} disabled={code.trim().length < 6}>{t('login.signIn')}</Button>
              </Group>
            </Stack>
          </form>
        </Card>
      </Center>
    );
  }

  return (
    <Center mih="100dvh" p="md">
      <BrandScene />
      <Card className="kt-sign-in" w={400} maw="100%" padding="xl">
        <form onSubmit={submit}>
          <Stack>
            {brand && (
              <Stack align="center" gap="sm">
                <BrandLogo height={88} />
                <BrandName height={34} ta="center" />
                {brand.loginText && <Text size="sm" c="dimmed" ta="center" style={{ whiteSpace: 'pre-line' }}>{brand.loginText}</Text>}
              </Stack>
            )}
            <Group justify="space-between" wrap="nowrap"><Title order={3}>{title}</Title><HelpLink to={WINDOW_HELP.login} icon /></Group>
            {err && <Alert color="red">{err}</Alert>}
            {cfg.data?.oidc && !first && (
              <Button component="a" href={`/api/v1/auth/oidc/start?returnTo=${encodeURIComponent(location.pathname === '/login' ? '/' : location.pathname)}`} variant="light">
                {cfg.data.oidcLabel || t('login.oidc')}
              </Button>
            )}
            {(cfg.data?.builtin || first) && (
              <>
                <KtTextInput rule={first ? rules.username : rules.any} {...(first ? info('username', t('login.username')) : { label: t('login.username') })} value={username} onChange={(e) => setUsername(e.currentTarget.value)} autoComplete="username" required />
                {first && <TextInput {...info('displayName', t('login.displayName'))} value={name} onChange={(e) => setName(e.currentTarget.value)} />}
                <PasswordInput label={t('login.password')} description={first ? t('sec.resetHint', { n: MIN_PASSWORD }) : undefined} minLength={first ? MIN_PASSWORD : undefined} value={password} onChange={(e) => setPassword(e.currentTarget.value)} autoComplete={first ? 'new-password' : 'current-password'} required />
                <Button type="submit" loading={busy} disabled={!!first && !!rules.username(username)}>
                  {first ? t('login.createAdmin') : t('login.signIn')}
                </Button>
                {!first && passkeys && withPasskey}
              </>
            )}
          </Stack>
        </form>
      </Card>
    </Center>
  );
}
