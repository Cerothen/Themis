import { Stack, Tabs, Title } from '@mantine/core';
import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { useCan } from '../api/hooks';
import { pageById } from './appTree';

/** Renders a page of the tree: its title and tabs (tab chosen by the URL). */
export function TreePageView({ pageId, tabId }: { pageId: string; tabId?: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const nav = useNavigate();
  const page = pageById(pageId);
  if (!page || !can(page.perm)) return <Title order={3}>{t('common.notFound')}</Title>;
  const tabs = (page.tabs ?? []).filter((x) => can(x.perm));
  if (!tabs.length) {
    const Body = page.render;
    return (
      <Stack>
        <Title order={2}>{t(page.labelKey)}</Title>
        {Body && <Body />}
      </Stack>
    );
  }
  const active = tabs.find((x) => x.id === tabId) ?? tabs[0];
  return (
    <Stack>
      <Title order={2}>{t(page.labelKey)}</Title>
      <Tabs value={active.id} onChange={(v) => v && nav({ to: '/$page/$tab', params: { page: page.id, tab: v } })} keepMounted={false}>
        <Tabs.List style={{ overflowX: 'auto', flexWrap: 'nowrap' }}>
          {tabs.map((x) => (
            <Tabs.Tab key={x.id} value={x.id}>
              {t(x.labelKey)}
            </Tabs.Tab>
          ))}
        </Tabs.List>
        {tabs.map((x) => {
          const Body = x.render;
          return (
            <Tabs.Panel key={x.id} value={x.id} pt="md">
              {Body && <Body />}
            </Tabs.Panel>
          );
        })}
      </Tabs>
    </Stack>
  );
}
