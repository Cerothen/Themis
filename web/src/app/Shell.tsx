import { ActionIcon, AppShell, Avatar, Breadcrumbs, Burger, Group, Menu, NavLink, ScrollArea, Text, Anchor } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { notifications } from '@mantine/notifications';
import { IconDownload, IconLogout, IconSearch, IconUserCog } from '@tabler/icons-react';
import { Outlet, useLocation, useNavigate, useParams } from '@tanstack/react-router';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useCan, useLogout, useMe } from '../api/hooks';
import type { Wanted } from '../lib/findOption';
import { runsAsApp, useInstall } from '../lib/install';
import { KtEditorStack, useEditor } from '../kit/KtEditorStack';
import { appTree, pageById } from '../tree/appTree';
import { BrandFoot, BrandLogo, BrandName } from '../brand/Brand';
import { useBranding, useTitle } from './branding';
import { useLiveEvents } from './live';
import { PersonalSettings } from './PersonalSettings';
import { SearchPalette } from './SearchPalette';

export function Shell() {
  const { t } = useTranslation();
  const [open, { toggle, close }] = useDisclosure(false);
  const [search, setSearch] = useState(false);
  const [personal, setPersonal] = useState<{ wanted?: Wanted } | null>(null);
  const can = useCan();
  const me = useMe().data;
  const logout = useLogout();
  const install = useInstall();
  const nav = useNavigate();
  const params = useParams({ strict: false }) as { page?: string; tab?: string };
  const inHelp = /^\/help(\/|$)/.test(useLocation().pathname);
  const at = inHelp ? 'help' : (params.page ?? 'dashboard');
  const page = pageById(at);
  useLiveEvents();
  const brand = useBranding();

  const crumbs = [page && t(page.labelKey), params.tab && page?.tabs?.find((x) => x.id === params.tab) && t(page!.tabs!.find((x) => x.id === params.tab)!.labelKey)].filter(Boolean);
  // The help names the document itself.
  useTitle(...(inHelp ? [t('nav.help')] : [...crumbs].reverse()));

  return (
    <AppShell header={{ height: 52 }} navbar={{ width: 230, breakpoint: 'sm', collapsed: { mobile: !open } }} padding="md" styles={{ main: { background: 'var(--themis-page)' } }}>
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Group gap="sm" wrap="nowrap" style={{ minWidth: 0 }}>
            <Burger opened={open} onClick={toggle} hiddenFrom="sm" size="sm" aria-label={t('common.menu')} />
            {brand && (
              <Anchor component="button" type="button" underline="never" c="inherit" visibleFrom="sm" w={206} onClick={() => void nav({ to: '/' })}>
                <Group gap="xs" wrap="nowrap">
                  <BrandLogo height={30} />
                  <BrandName height={22} />
                </Group>
              </Anchor>
            )}
            <Breadcrumbs>
              {crumbs.map((c, i) => (i < crumbs.length - 1 ? <Anchor key={i} component="button" type="button" onClick={() => void nav({ to: '/$page', params: { page: page!.id } })} size="sm">{c}</Anchor> : <Text key={i} size="sm" fw={600}>{c}</Text>))}
            </Breadcrumbs>
          </Group>
          <Group gap="xs" wrap="nowrap">
            <ActionIcon variant="subtle" onClick={() => setSearch(true)} aria-label={t('search.open')} title="Ctrl+K">
              <IconSearch size={18} />
            </ActionIcon>
            <Menu position="bottom-end">
              <Menu.Target>
                <ActionIcon variant="subtle" aria-label={t('common.account')}>
                  <Avatar size="sm" radius="xl">{(me?.name || '?').slice(0, 1).toUpperCase()}</Avatar>
                </ActionIcon>
              </Menu.Target>
              <Menu.Dropdown>
                <Menu.Label>{me?.name}</Menu.Label>
                <Menu.Item leftSection={<IconUserCog size={14} />} onClick={() => setPersonal({})}>{t('personal.title')}</Menu.Item>
                {!runsAsApp() && <Menu.Item leftSection={<IconDownload size={14} />} onClick={install ?? (() => notifications.show({ title: t('install.title'), message: t('install.how'), autoClose: 20_000 }))}>{t('install.title')}</Menu.Item>}
                <Menu.Item leftSection={<IconLogout size={14} />} onClick={() => logout.mutate()}>{t('common.signOut')}</Menu.Item>
              </Menu.Dropdown>
            </Menu>
          </Group>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="xs">
        <BrandFoot />
        <ScrollArea>
          {appTree.map((g) => {
            const pages = g.pages.filter((p) => can(p.perm));
            if (!pages.length) return null;
            return (
              <div key={g.id}>
                {g.labelKey && <Text size="xs" c="dimmed" tt="uppercase" px="sm" pt="sm" pb={4}>{t(g.labelKey)}</Text>}
                {pages.map((p) => (
                  <NavLink
                    key={p.id}
                    label={t(p.labelKey)}
                    leftSection={<p.icon size={18} />}
                    active={at === p.id}
                    onClick={() => {
                      close();
                      void nav({ to: '/$page', params: { page: p.id } });
                    }}
                  />
                ))}
              </div>
            );
          })}
        </ScrollArea>
      </AppShell.Navbar>
      <AppShell.Main>
        <KtEditorStack>
          <OpenFromLink />
          <Outlet />
          <SearchPalette opened={search} setOpened={setSearch} openPersonal={(wanted) => setPersonal({ wanted })} />
        </KtEditorStack>
      </AppShell.Main>
      <PersonalSettings opened={!!personal} wanted={personal?.wanted} onClose={() => setPersonal(null)} />
    </AppShell>
  );
}

/** Opens the item a link names, such as ?open=device:ID in a notification. */
function OpenFromLink() {
  const ed = useEditor();
  const nav = useNavigate();
  const { search, pathname } = useLocation();
  const what = (search as { open?: string }).open;
  useEffect(() => {
    const [kind, id] = String(what ?? '').split(':');
    if (!kind || !id) return;
    void nav({ to: pathname, search: {}, replace: true }).then(() => ed.open(kind, id));
  }, [what]);
  return null;
}
