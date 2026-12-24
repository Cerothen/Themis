import { Alert, Button, Card, Center, Group, PasswordInput, Stack, Text, TextInput, Title } from '@mantine/core';
import { useQueryClient } from '@tanstack/react-query';
import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { errorText } from '../api/errors';
import { HelpLink, info } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { KtTextInput } from '../kit/KtInput';
import { rules } from '../lib/validate';
import { MIN_PASSWORD } from '../lib/password';
import { useAuthConfig } from '../api/hooks';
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
  const first = cfg.data?.firstRun;

  const title = first ? t('login.firstRunTitle') : t('login.title');
  useTitle(title);
  const brand = useBranding();

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setErr('');
    try {
      if (first) await unwrap(api.POST('/api/v1/auth/first-run', { body: { username, name: name || username, password } }));
      else await unwrap(api.POST('/api/v1/auth/login', { body: { username, password } }));
      await qc.invalidateQueries();
    } catch (x) {
      setErr(errorText(x));
    } finally {
      setBusy(false);
    }
  };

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
              </>
            )}
          </Stack>
        </form>
      </Card>
    </Center>
  );
}
