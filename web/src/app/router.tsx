import { Center, Loader } from '@mantine/core';
import { createRootRoute, createRoute, createRouter, redirect, useNavigate, useSearch } from '@tanstack/react-router';
import { useEffect } from 'react';
import { useMe, useVersion } from '../api/hooks';
import { LoginPage } from '../pages/LoginPage';
import { appTree, type TreePage } from '../tree';
import { TreePageView } from '../tree/TreePageView';
import { Shell } from './Shell';

function AuthGate() {
  const me = useMe();
  const version = useVersion();
  useEffect(() => {
    if (version.data?.product) document.title = version.data.product;
  }, [version.data?.product]);
  if (me.isLoading) {
    return (
      <Center mih="100vh">
        <Loader />
      </Center>
    );
  }
  if (!me.data) return <LoginPage />;
  return <Shell />;
}

const rootRoute = createRootRoute({ component: AuthGate });

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  beforeLoad: () => {
    throw redirect({ to: `/${appTree.sidebar[0].id}` });
  },
});

function pageRoute(page: TreePage) {
  function PageComponent() {
    const me = useMe();
    const search = useSearch({ strict: false }) as { tab?: string };
    const navigate = useNavigate();
    return (
      <TreePageView
        page={page}
        role={me.data?.role}
        tab={search.tab}
        onTab={(tab) => navigate({ to: `/${page.id}`, search: { tab } as never })}
      />
    );
  }
  return createRoute({
    getParentRoute: () => rootRoute,
    path: `/${page.id}`,
    validateSearch: (s: Record<string, unknown>) => ({ tab: typeof s.tab === 'string' ? s.tab : undefined }),
    component: PageComponent,
  });
}

const routeTree = rootRoute.addChildren([indexRoute, ...[...appTree.sidebar, ...appTree.unstructured].map(pageRoute)]);

export const router = createRouter({ routeTree, defaultPreload: 'intent' });
