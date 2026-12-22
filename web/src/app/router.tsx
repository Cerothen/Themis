import { createRootRoute, createRoute, createRouter, redirect } from '@tanstack/react-router';
import { Root } from './Root';
import { TreePageView } from '../tree/TreePageView';

const rootRoute = createRootRoute({ component: Root });
const index = createRoute({ getParentRoute: () => rootRoute, path: '/', beforeLoad: () => { throw redirect({ to: '/$page', params: { page: 'dashboard' } }); } });
const pageRoute = createRoute({ getParentRoute: () => rootRoute, path: '/$page', component: function P() { return <TreePageView pageId={pageRoute.useParams().page} />; } });
const tabRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/$page/$tab',
  component: function T() {
    const { page, tab } = tabRoute.useParams();
    return <TreePageView pageId={page} tabId={tab} />;
  },
});

export const router = createRouter({ routeTree: rootRoute.addChildren([index, pageRoute, tabRoute]) });
declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
