import { Button, Group, Modal, Select, Stack, Tabs, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { useMe } from '../api/hooks';
import { LANGUAGES, setLanguage } from '../i18n';
import { NotificationSettings } from '../pages/Notifications';
import { PasswordForm, SessionsTab, TokensTab } from './SecurityTabs';

import { THEMES } from './themes';

type Prefs = Schemas['Preferences'];

/** The signed-in person's own settings.  */
export function PersonalSettings({ opened, onClose }: { opened: boolean; onClose: () => void }) {
  const { t } = useTranslation();
  const me = useMe().data;
  const qc = useQueryClient();
  const [p, setP] = useState<Prefs | null>(null);
  useEffect(() => {
    if (me && opened) setP({ name: me.name, email: me.email, theme: me.theme, language: me.language as Prefs['language'], timezone: me.timezone, dateFormat: me.dateFormat });
  }, [me, opened]);
  const save = useMutation({
    mutationFn: (b: Prefs) => unwrap(api.PUT('/api/v1/me', { body: b })),
    onSuccess: async (m) => {
      qc.setQueryData(['me'], m);
      await setLanguage(m.language || navigator.language.slice(0, 2));
      notifications.show({ message: t('common.saved'), color: 'green' });
      onClose();
    },
    onError: (e) => notifications.show({ message: errorText(e), color: 'red' }),
  });
  if (!p) return null;
  const set = <K extends keyof Prefs>(k: K, v: Prefs[K]) => setP({ ...p, [k]: v });
  const zones = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') ?? [];
  return (
    <Modal opened={opened} onClose={onClose} title={t('personal.title')} size="lg" fullScreen={false}>
      <Tabs defaultValue="general">
        <Tabs.List mb="md" style={{ overflowX: 'auto', flexWrap: 'nowrap' }}>
          {(['general', 'notifications', 'sessions', 'tokens'] as const).map((x) => (
            <Tabs.Tab key={x} value={x}>
              {t(`personal.${x}`)}
            </Tabs.Tab>
          ))}
        </Tabs.List>
        <Tabs.Panel value="general">
          <Stack>
            <TextInput label={t('personal.name')} value={p.name} onChange={(e) => set('name', e.currentTarget.value)} />
            <TextInput label={t('personal.email')} value={p.email} onChange={(e) => set('email', e.currentTarget.value)} />
            <Select label={t('personal.theme')} data={THEMES.map((x) => ({ value: x.id, label: x.name }))} value={p.theme || 'dark'} onChange={(v) => v && set('theme', v)} allowDeselect={false} />
            <Select label={t('personal.language')} data={[{ value: '', label: t('personal.browserLanguage') }, ...LANGUAGES.map((l) => ({ value: l.id, label: l.name }))]} value={p.language} onChange={(v) => set('language', (v ?? '') as Prefs['language'])} allowDeselect={false} />
            <Select label={t('personal.timezone')} data={zones} value={p.timezone || null} onChange={(v) => set('timezone', v ?? '')} searchable clearable placeholder={t('personal.browserTimezone')} />
            <Text size="xs" c="dimmed">{t('personal.timezoneHint')}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
              <Button loading={save.isPending} onClick={() => save.mutate(p)}>{t('common.save')}</Button>
            </Group>
          </Stack>
        </Tabs.Panel>
        <Tabs.Panel value="notifications">
          <NotificationSettings />
        </Tabs.Panel>
        <Tabs.Panel value="sessions">
          <Stack>
            {!!me?.username && <PasswordForm />}
            <SessionsTab />
          </Stack>
        </Tabs.Panel>
        <Tabs.Panel value="tokens">
          <TokensTab />
        </Tabs.Panel>
      </Tabs>
    </Modal>
  );
}
