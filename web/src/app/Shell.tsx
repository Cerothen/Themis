import { AppShell, Anchor, Avatar, Breadcrumbs, Burger, Group, Menu, NavLink, ScrollArea, Text, Title, UnstyledButton } from '@mantine/core';
import { useDisclosure } from '@mantine/hooks';
import { IconLogout } from '@tabler/icons-react';
import { useQueryClient } from '@tanstack/react-query';
import { Link, Outlet, useRouterState } from '@tanstack/react-router';
import { api } from '../api/client';
import { useMe, useVersion } from '../api/hooks';
import { useLiveEvents } from '../api/live';
import { allowed, appTree } from '../tree';

/** Sidebar navigation plus a header with page context on every page. */
export function Shell() {
  const [opened, { toggle, close }] = useDisclosure();
  const me = useMe();
  const version = useVersion();
  const qc = useQueryClient();
  const { pathname, search } = useRouterState({ select: (s) => ({ pathname: s.location.pathname, search: s.location.search }) });
  const pageId = pathname.split('/')[1];
  const page = [...appTree.sidebar, ...appTree.unstructured].find((p) => p.id === pageId);
  const tabId = (search as { tab?: string }).tab;
  const tab = page?.tabs?.find((t) => t.id === tabId) ?? page?.tabs?.[0];
  const role = me.data?.role;
  useLiveEvents(!!me.data);

  async function logout() {
    await api.POST('/api/v1/auth/logout');
    await qc.invalidateQueries();
  }

  return (
    <AppShell header={{ height: 60 }} navbar={{ width: 240, breakpoint: 'sm', collapsed: { mobile: !opened } }} padding="md">
      <AppShell.Header>
        <Group h="100%" px="md" justify="space-between" wrap="nowrap">
          <Group gap="sm" wrap="nowrap" style={{ minWidth: 0 }}>
            <Burger opened={opened} onClick={toggle} hiddenFrom="sm" size="sm" aria-label="Toggle navigation" />
            <div style={{ minWidth: 0 }}>
              <Breadcrumbs separatorMargin={6} styles={{ breadcrumb: { fontSize: 12 } }}>
                <Text size="xs" c="dimmed">
                  {version.data?.product}
                </Text>
                {page && tab && page.tabs && page.tabs.length > 1 && (
                  <Anchor component={Link} to={`/${page.id}`} size="xs" c="dimmed">
                    {page.label}
                  </Anchor>
                )}
              </Breadcrumbs>
              <Title order={3} lh={1.2} style={{ whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                {page?.tabs && page.tabs.length > 1 && tab ? tab.label : page?.label}
              </Title>
            </div>
          </Group>
          <Menu position="bottom-end" withArrow>
            <Menu.Target>
              <UnstyledButton aria-label="Account menu">
                <Group gap="xs" wrap="nowrap">
                  <Avatar size="sm" radius="xl" color="blue">
                    {me.data?.displayName?.slice(0, 1).toUpperCase()}
                  </Avatar>
                  <Text size="sm" visibleFrom="sm">
                    {me.data?.displayName}
                  </Text>
                </Group>
              </UnstyledButton>
            </Menu.Target>
            <Menu.Dropdown>
              <Menu.Label>Role: {role}</Menu.Label>
              <Menu.Item leftSection={<IconLogout size={14} />} onClick={logout}>
                Sign out
              </Menu.Item>
            </Menu.Dropdown>
          </Menu>
        </Group>
      </AppShell.Header>
      <AppShell.Navbar p="xs">
        <AppShell.Section grow component={ScrollArea}>
          {appTree.sidebar
            .filter((p) => allowed(role, p.role))
            .map((p) => (
              <NavLink
                key={p.id}
                component={Link}
                to={`/${p.id}`}
                label={p.label}
                leftSection={<p.icon size={18} stroke={1.6} />}
                active={p.id === pageId}
                onClick={close}
              />
            ))}
        </AppShell.Section>
        <AppShell.Section>
          <Text size="xs" c="dimmed" px="sm">
            {version.data?.server}
          </Text>
        </AppShell.Section>
      </AppShell.Navbar>
      <AppShell.Main>
        {page?.description && (
          <Text c="dimmed" size="sm" mb="md">
            {page.description}
          </Text>
        )}
        <Outlet />
      </AppShell.Main>
    </AppShell>
  );
}
