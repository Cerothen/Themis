import '@mantine/core/styles.css';
import '@mantine/notifications/styles.css';
import 'mantine-datatable/styles.css';
import './kit/table.css';
import './i18n';
import { MantineProvider } from '@mantine/core';
import { Notifications } from '@mantine/notifications';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { RouterProvider } from '@tanstack/react-router';
import { StrictMode, useEffect } from 'react';
import { createRoot } from 'react-dom/client';
import { useMe } from './api/hooks';
import { router } from './app/router';
import { ABOVE_WINDOWS, applyThemeVars, mantineTheme, themeById, usePreviewedTheme } from './app/themes';
import { HelpProvider } from './help/help';
import { ConfirmProvider } from './kit/KtConfirm';

const queryClient = new QueryClient({ defaultOptions: { queries: { staleTime: 10_000, refetchOnWindowFocus: true } } });

/** Applies the signed-in person's theme. */
function Themed() {
  const saved = useMe().data?.theme;
  const th = themeById(usePreviewedTheme() ?? saved);
  useEffect(() => applyThemeVars(th), [th]);
  return (
    <MantineProvider theme={mantineTheme(th)} forceColorScheme={th.scheme}>
      <Notifications position="top-right" zIndex={ABOVE_WINDOWS + 100} />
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
