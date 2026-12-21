import { Button, Center, Loader, Stack, Text } from '@mantine/core';
import { useLocation, useNavigate } from '@tanstack/react-router';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { errorText } from '../api/errors';
import { useMe } from '../api/hooks';
import { setLanguage } from '../i18n';
import { LoginPage } from './LoginPage';
import { Shell } from './Shell';

/** Signed in: the shell. Otherwise sign-in. */
export function Root() {
  const { t } = useTranslation();
  const me = useMe();
  const nav = useNavigate();
  const atLogin = useLocation().pathname === '/login';
  const lang = me.data?.language;
  useEffect(() => {
    void setLanguage(lang || navigator.language.slice(0, 2));
  }, [lang]);
  const signedIn = !!me.data;
  useEffect(() => {
    if (signedIn && atLogin) void nav({ to: '/', replace: true });
  }, [signedIn, atLogin, nav]);
  if (me.isLoading) return <Center mih="100dvh"><Loader /></Center>;
  if (me.error && !me.data)
    return <Center mih="100dvh"><Stack align="center"><Text>{errorText(me.error)}</Text><Button onClick={() => void me.refetch()} loading={me.isFetching}>{t('common.retry')}</Button></Stack></Center>;
  return me.data ? <Shell /> : <LoginPage />;
}
