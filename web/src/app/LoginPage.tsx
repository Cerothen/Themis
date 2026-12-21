import { Alert, Button, Card, Center, PasswordInput, Stack, TextInput, Title } from '@mantine/core';
import { useQueryClient } from '@tanstack/react-query';
import { useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap } from '../api/client';
import { ApiError } from '../api/errors';
import { useAuthConfig } from '../api/hooks';

/** Sign-in, and the first-run form that creates the first administrator. */
export function LoginPage() {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const cfg = useAuthConfig();
  const [username, setUsername] = useState('');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [err, setErr] = useState('');
  const [busy, setBusy] = useState(false);
  const first = cfg.data?.firstRun;

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setErr('');
    try {
      if (first) await unwrap(api.POST('/api/v1/auth/first-run', { body: { username, name: name || username, password } }));
      else await unwrap(api.POST('/api/v1/auth/login', { body: { username, password } }));
      await qc.invalidateQueries();
    } catch (x) {
      setErr(x instanceof ApiError ? t(`errors.${x.code}`, { defaultValue: t('errors.unknown') }) : t('errors.unknown'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Center mih="100dvh" p="md">
      <Card withBorder w={380} maw="100%" padding="lg">
        <form onSubmit={submit}>
          <Stack>
            <Title order={3}>{first ? t('login.firstRunTitle') : t('login.title')}</Title>
            {err && <Alert color="red">{err}</Alert>}
            {cfg.data?.oidc && !first && (
              <Button component="a" href="/api/v1/auth/oidc/start" variant="light">
                {cfg.data.oidcLabel || t('login.oidc')}
              </Button>
            )}
            {(cfg.data?.builtin || first) && (
              <>
                <TextInput label={t('login.username')} value={username} onChange={(e) => setUsername(e.currentTarget.value)} autoComplete="username" required />
                {first && <TextInput label={t('login.displayName')} value={name} onChange={(e) => setName(e.currentTarget.value)} />}
                <PasswordInput label={t('login.password')} value={password} onChange={(e) => setPassword(e.currentTarget.value)} autoComplete={first ? 'new-password' : 'current-password'} required />
                <Button type="submit" loading={busy}>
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
