import '@mantine/core/styles.css';
import '@mantine/notifications/styles.css';
import 'mantine-datatable/styles.css';
import './brand/brand.css';
import './kit/table.css';
import './i18n';
import './lib/install';
import { MantineProvider } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { Notifications, notifications } from '@mantine/notifications';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { StrictMode, useEffect, useMemo } from 'react';
import { createRoot } from 'react-dom/client';
import { ApiError } from './api/errors';
import { useMe } from './api/hooks';
import { whenBuildSeen, whenSignedOut } from './api/http';
import { useBranding, useTabIcon } from './app/branding';
import { router } from './app/router';
import { ABOVE_WINDOWS, applyThemeVars, mantineTheme, themeById, usePreviewedTheme } from './app/themes';
import { HelpProvider } from './help/help';
import { ConfirmProvider } from './kit/KtConfirm';
import { KtFullText } from './kit/KtFullText';
import { NewVersion } from './kit/NewVersion';
import { webUpdater } from './lib/webUpdate';

// Asking again helps when the server could not be reached, never when it said no.
const retry = (failures: number, e: unknown) => failures < 3 && !(e instanceof ApiError && e.status < 500);
const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 10_000, refetchOnWindowFocus: true, retry } } });
whenSignedOut(() => void queryClient.invalidateQueries({ queryKey: ['me'] }));

/** Applies the signed-in person's theme. */
function Themed() {
  const saved = useMe().data?.theme;
  const dark = useMediaQuery('(prefers-color-scheme: dark)', undefined, { getInitialValueInEffect: false });
  const th = themeById(usePreviewedTheme() ?? saved, dark);
  const brand = useBranding(), color = brand?.color, ownLogo = !!brand?.logo;
  const theme = useMemo(() => mantineTheme(th, color, ownLogo), [th, color, ownLogo]);
  useTabIcon();
  useEffect(() => applyThemeVars(th), [th]);
  return (
    <MantineProvider theme={theme} forceColorScheme={th.scheme}>
      <Notifications position="top-right" zIndex={ABOVE_WINDOWS + 100} />
      <KtFullText />
      <ConfirmProvider>
        <HelpProvider>
          <RouterProvider router={router} />
        </HelpProvider>
      </ConfirmProvider>
    </MantineProvider>
  );
}

// A page from before an update asks for parts that the server no longer has. The new page has them;
// one that was only just loaded is not the reason, and must not load again and again.
window.addEventListener('vite:preloadError', () => {
  const key = 'reloaded-for-update';
  if (Date.now() - Number(sessionStorage.getItem(key) ?? 0) < 60_000) return;
  sessionStorage.setItem(key, String(Date.now()));
  location.reload();
});

const updater = webUpdater({
  busy: () => queryClient.isMutating() > 0,
  offer: (now) => notifications.show({ id: 'web-update', autoClose: false, message: <NewVersion onUpdate={now} /> }),
});
whenBuildSeen((build) => void updater.seen(build));
router.subscribe('onResolved', (e) => { if (e.pathChanged) updater.moved(); });

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <Themed />
    </QueryClientProvider>
  </StrictMode>,
);
