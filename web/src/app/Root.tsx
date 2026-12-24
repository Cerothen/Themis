import { Button, Center, Container, Group, Stack, Text } from '@mantine/core';
import { Outlet, useLocation, useNavigate } from '@tanstack/react-router';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { errorText } from '../api/errors';
import { useMe } from '../api/hooks';
import { setLanguage } from '../i18n';
import { Waiting } from '../brand/Brand';
import { LoginPage } from './LoginPage';
import { Shell } from './Shell';

/** Signed in: the shell. Otherwise sign-in. */
export function Root() {
  const { t } = useTranslation();
  const me = useMe();
  const nav = useNavigate();
  const path = useLocation().pathname;
  const atLogin = path === '/login';
  const lang = me.data?.language;
  useEffect(() => {
    void setLanguage(lang || navigator.language.slice(0, 2));
  }, [lang]);
  const signedIn = !!me.data;
  useEffect(() => {
    if (signedIn && atLogin) void nav({ to: '/', replace: true });
  }, [signedIn, atLogin, nav]);
  if (me.isLoading) return <Center mih="100dvh"><Waiting height={96} /></Center>;
  if (me.error && !me.data)
    return <Center mih="100dvh"><Stack align="center"><Text>{errorText(me.error)}</Text><Button onClick={() => void me.refetch()} loading={me.isFetching}>{t('common.retry')}</Button></Stack></Center>;
  if (me.data) return path.startsWith('/screen/') ? <Outlet /> : <Shell />;
  // The help can be read before signing in; it holds nothing about this household.
  if (/^\/help(\/|$)/.test(path))
    return (
      <Container size="xl" py="md">
        <Group justify="flex-end"><Button variant="light" onClick={() => void nav({ to: '/' })}>{t('login.signIn')}</Button></Group>
        <Outlet />
      </Container>
    );
  return <LoginPage />;
}
