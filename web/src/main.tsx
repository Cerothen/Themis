import '@mantine/core/styles.css';
import '@mantine/notifications/styles.css';
import 'mantine-datatable/styles.css';
import './kit/table.css';
import './i18n';
import { MantineProvider } from '@mantine/core';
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
  const th = themeById(usePreviewedTheme() ?? saved);
  const color = useBranding()?.color;
  const theme = useMemo(() => mantineTheme(th, color), [th, color]);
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

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <Themed />
    </QueryClientProvider>
  </StrictMode>,
);
