import { Group, Stack, Tabs, Title } from '@mantine/core';
import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { useCan } from '../api/hooks';
import { usePageName } from '../app/branding';
import { HelpLink, HelpTopic } from '../help/help';
import { pageHelp } from '../help/topics';
import { pageById } from './appTree';

function Head({ label, help }: { label: string; help: string }) {
  return (
    <Group justify="space-between" wrap="nowrap">
      <Title order={2}>{label}</Title>
      <HelpLink to={help} />
    </Group>
  );
}

/** Renders a page of the tree: its title and tabs (tab chosen by the URL). */
export function TreePageView({ pageId, tabId }: { pageId: string; tabId?: string }) {
  const { t } = useTranslation();
  const can = useCan();
  const pageName = usePageName();
  const nav = useNavigate();
  const page = pageById(pageId);
  if (!page || !can(page.perm)) return <Title order={3}>{t('common.notFound')}</Title>;
  const tabs = (page.tabs ?? []).filter((x) => can(x.perm));
  if (!tabs.length) {
    const Body = page.render;
    return (
      <Stack>
        <Head label={pageName(page)} help={pageHelp(page.id)} />
        <HelpTopic value={pageHelp(page.id)}>{Body && <Body />}</HelpTopic>
      </Stack>
    );
  }
  const active = tabs.find((x) => x.id === tabId) ?? tabs[0];
  return (
    <Stack>
      <Head label={pageName(page)} help={pageHelp(page.id, active.id)} />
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
              <HelpTopic value={pageHelp(page.id, x.id)}>{Body && <Body />}</HelpTopic>
            </Tabs.Panel>
          );
        })}
      </Tabs>
    </Stack>
  );
}
