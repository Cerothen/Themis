import { Button, Group, Modal, Select, Stack, Tabs, Text, TextInput } from '@mantine/core';
import { notifications } from '@mantine/notifications';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { api, unwrap, type Schemas } from '../api/client';
import { errorText } from '../api/errors';
import { info, HelpTitle, HelpTopic } from '../help/help';
import { WINDOW_HELP } from '../help/topics';
import { KtTextInput } from '../kit/KtInput';
import { showOption, type Wanted } from '../lib/findOption';
import { rules } from '../lib/validate';
import { useMe } from '../api/hooks';
import { LANGUAGES, setLanguage } from '../i18n';
import { NotificationSettings } from '../pages/Notifications';
import { SecondStep } from './SecondStep';
import { PasswordForm, SessionsTab, TokensTab } from './SecurityTabs';

import { previewTheme, themeById, THEMES } from './themes';

type Prefs = Schemas['Preferences'];

function ThemeOption({ id, name, checked }: { id: string; name: string; checked: boolean }) {
  const th = themeById(id);
  return (
    <Group gap="xs" data-theme={id} onMouseEnter={() => previewTheme(id)} style={{ flex: 1 }}>
      <Group gap={0} style={{ borderRadius: 4, overflow: 'hidden', border: '1px solid var(--mantine-color-default-border)' }}>
        {[th.page, th.surface, `var(--mantine-color-${th.primary}-6)`].map((c, i) => <div key={i} style={{ width: 14, height: 14, background: c }} />)}
      </Group>
      <Text size="sm" fw={checked ? 700 : undefined}>{name}</Text>
    </Group>
  );
}

/** The signed-in person's own settings. */
const HELP = { notifications: WINDOW_HELP['personal/notifications'], sessions: WINDOW_HELP['personal/sessions'], tokens: WINDOW_HELP['personal/tokens'] };

export function PersonalSettings({ opened, wanted, onClose }: { opened: boolean; /** The option it is opened for. */ wanted?: Wanted; onClose: () => void }) {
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
  // The whole app wears the theme under the cursor while choosing, and the chosen one until it is saved or dropped.
  const chosen = p?.theme;
  useEffect(() => {
    if (!opened) previewTheme(null);
    else if (chosen !== undefined) previewTheme(chosen);
  }, [opened, chosen]);
  const [tab, setTab] = useState('general');
  const body = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!wanted) return;
    setTab(wanted.tab ?? 'general');
    return showOption(() => body.current, wanted);
  }, [wanted]);
  const help = tab in HELP ? HELP[tab as keyof typeof HELP] : WINDOW_HELP.personal;
  if (!p) return null;
  const set = <K extends keyof Prefs>(k: K, v: Prefs[K]) => setP({ ...p, [k]: v });
  const zones = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') ?? [];
  return (
    <Modal opened={opened} onClose={onClose} title={<HelpTitle to={help}>{t('personal.title')}</HelpTitle>} size="lg" fullScreen={false}>
      <HelpTopic value={help}>
      <Tabs ref={body} value={tab} onChange={(v) => v && setTab(v)}>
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
            <KtTextInput rule={rules.email} {...info('email', t('personal.email'))} value={p.email} onChange={(e) => set('email', e.currentTarget.value)} />
            <Select label={t('personal.theme')} data={[{ value: '', label: t('personal.themeAuto') }, ...THEMES.map((x) => ({ value: x.id, label: x.name }))]} value={p.theme} onChange={(v) => v !== null && set('theme', v)} allowDeselect={false}
              maxDropdownHeight={420}
              onDropdownClose={() => previewTheme(p.theme)}
              onKeyUp={() => { const id = document.querySelector('[data-combobox-selected] [data-theme]')?.getAttribute('data-theme'); if (id != null) previewTheme(id); }}
              renderOption={({ option, checked }) => <ThemeOption id={option.value} name={option.label} checked={!!checked} />} />
            <Select label={t('personal.language')} data={[{ value: '', label: t('personal.browserLanguage') }, ...LANGUAGES.map((l) => ({ value: l.id, label: l.name }))]} value={p.language} onChange={(v) => set('language', (v ?? '') as Prefs['language'])} allowDeselect={false} />
            <Select label={t('personal.timezone')} data={zones} value={p.timezone || null} onChange={(v) => set('timezone', v ?? '')} searchable clearable placeholder={t('personal.browserTimezone')} />
            <Text size="xs" c="dimmed">{t('personal.timezoneHint')}</Text>
            <Group justify="flex-end">
              <Button variant="default" onClick={onClose}>{t('common.cancel')}</Button>
              <Button loading={save.isPending} disabled={!!rules.email(p.email)} onClick={() => save.mutate(p)}>{t('common.save')}</Button>
            </Group>
          </Stack>
        </Tabs.Panel>
        <Tabs.Panel value="notifications">
          <NotificationSettings />
        </Tabs.Panel>
        <Tabs.Panel value="sessions">
          <Stack>
            {!!me?.username && <PasswordForm />}
            {!!me?.username && <SecondStep />}
            <SessionsTab />
          </Stack>
        </Tabs.Panel>
        <Tabs.Panel value="tokens">
          <TokensTab />
        </Tabs.Panel>
      </Tabs>
      </HelpTopic>
    </Modal>
  );
}
