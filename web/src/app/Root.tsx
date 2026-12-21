import { Center, Loader } from '@mantine/core';
import { useEffect } from 'react';
import { useMe } from '../api/hooks';
import { setLanguage } from '../i18n';
import { LoginPage } from './LoginPage';
import { Shell } from './Shell';

/** Signed in: the shell. Otherwise sign-in. */
export function Root() {
  const me = useMe();
  const lang = me.data?.language;
  useEffect(() => {
    void setLanguage(lang || navigator.language.slice(0, 2));
  }, [lang]);
  if (me.isLoading) return <Center mih="100dvh"><Loader /></Center>;
  return me.data ? <Shell /> : <LoginPage />;
}
