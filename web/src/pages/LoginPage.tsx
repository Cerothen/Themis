import { Alert, Button, Center, Divider, Paper, PasswordInput, Stack, Text, TextInput, Title } from '@mantine/core';
import { useQueryClient } from '@tanstack/react-query';
import { useState, type FormEvent } from 'react';
import { api, unwrap } from '../api/client';
import { useProviders, useSetupStatus, useVersion } from '../api/hooks';

/** Sign-in, or first-run creation of the admin account. */
export function LoginPage() {
  const qc = useQueryClient();
  const setup = useSetupStatus();
  const providers = useProviders();
  const version = useVersion();
  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(new URLSearchParams(location.search).get('error'));
  const [busy, setBusy] = useState(false);
  const needsSetup = setup.data?.needsSetup ?? false;
  const product = version.data?.product ?? '';

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      if (needsSetup) {
        await unwrap(api.POST('/api/v1/system/setup', { body: { username, displayName, password } }));
      } else {
        await unwrap(api.POST('/api/v1/auth/login', { body: { username, password } }));
      }
      await qc.invalidateQueries();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  const oidcUrl = `/api/v1/auth/oidc/start?returnTo=${encodeURIComponent(location.pathname)}`;

  return (
    <Center mih="100vh" p="md">
      <Paper withBorder p="xl" radius="md" w={380} maw="100%">
        <form onSubmit={submit}>
          <Stack>
            <div>
              <Title order={2}>{needsSetup ? 'Create the admin account' : `Sign in${product ? ` to ${product}` : ''}`}</Title>
              {needsSetup && (
                <Text size="sm" c="dimmed">
                  No accounts exist yet. This first account becomes the administrator.
                </Text>
              )}
            </div>
            {error && <Alert color="red">{error}</Alert>}
            {(needsSetup || providers.data?.builtin) && (
              <>
                <TextInput label="Username" value={username} onChange={(e) => setUsername(e.currentTarget.value)} required autoComplete="username" />
                {needsSetup && (
                  <TextInput label="Display name" value={displayName} onChange={(e) => setDisplayName(e.currentTarget.value)} />
                )}
                <PasswordInput
                  label="Password"
                  description={needsSetup ? 'At least 10 characters' : undefined}
                  value={password}
                  onChange={(e) => setPassword(e.currentTarget.value)}
                  required
                  autoComplete={needsSetup ? 'new-password' : 'current-password'}
                />
                <Button type="submit" loading={busy}>
                  {needsSetup ? 'Create account' : 'Sign in'}
                </Button>
              </>
            )}
            {!needsSetup && providers.data?.oidc && (
              <>
                {providers.data.builtin && <Divider label="or" />}
                <Button component="a" href={oidcUrl} variant="default">
                  Sign in with single sign-on
                </Button>
              </>
            )}
          </Stack>
        </form>
      </Paper>
    </Center>
  );
}
