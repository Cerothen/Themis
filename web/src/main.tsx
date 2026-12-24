import '@mantine/core/styles.css';
import '@mantine/notifications/styles.css';
import 'mantine-datatable/styles.css';
import './brand/brand.css';
import './kit/table.css';
import './i18n';
import './lib/install';
import { MantineProvider } from '@mantine/core';
import { useMediaQuery } from '@mantine/hooks';
import { Notifications } from '@mantine/notifications';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { StrictMode, useEffect, useMemo } from 'react';
import { createRoot } from 'react-dom/client';
import { useMe } from './api/hooks';
import { useBranding, useTabIcon } from './app/branding';
import { router } from './app/router';
import { ABOVE_WINDOWS, applyThemeVars, mantineTheme, themeById, usePreviewedTheme } from './app/themes';
import { HelpProvider } from './help/help';
import { ConfirmProvider } from './kit/KtConfirm';
import { KtFullText } from './kit/KtFullText';

const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 10_000, refetchOnWindowFocus: true } } });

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

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <Themed />
    </QueryClientProvider>
  </StrictMode>,
);
