import { createRootRoute, createRoute, createRouter, redirect } from '@tanstack/react-router';
import { Root } from './Root';
import { HelpPage } from '../help/HelpPage';
import { LiveScreenPage } from '../pages/LiveSession';
import { TreePageView } from '../tree/TreePageView';

const rootRoute = createRootRoute({ component: Root });
const index = createRoute({ getParentRoute: () => rootRoute, path: '/', beforeLoad: () => { throw redirect({ to: '/$page', params: { page: 'dashboard' } }); } });
const pageRoute = createRoute({ getParentRoute: () => rootRoute, path: '/$page', component: function P() { return <TreePageView pageId={pageRoute.useParams().page} />; } });
const helpRoute = createRoute({ getParentRoute: () => rootRoute, path: '/help', component: HelpPage });
const helpDocRoute = createRoute({ getParentRoute: () => rootRoute, path: '/help/$', component: HelpPage });
/** The live screen in a tab of its own, without the shell ([Root]). */
const screenRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/screen/$device',
  // The bare address only watches: nobody takes control without having asked for it.
  validateSearch: (s: Record<string, unknown>): { control?: boolean } => (s.control === true ? { control: true } : {}),
  component: function S() {
    const go = screenRoute.useNavigate();
    // In the address, so that loading the page again goes on the same way.
    return <LiveScreenPage id={screenRoute.useParams().device} viewOnly={!screenRoute.useSearch().control} onViewOnly={(v) => void go({ search: v ? {} : { control: true }, replace: true })} />;
  },
});
const tabRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/$page/$tab',
  component: function T() {
    const { page, tab } = tabRoute.useParams();
    return <TreePageView pageId={page} tabId={tab} />;
  },
});

export const router = createRouter({ routeTree: rootRoute.addChildren([index, helpRoute, helpDocRoute, screenRoute, pageRoute, tabRoute]) });
declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
