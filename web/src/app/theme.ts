import { createTheme } from '@mantine/core';

/** Base theme. Branding (primary colour, radius) is applied over this at runtime. */
export const theme = createTheme({
  primaryColor: 'blue',
  defaultRadius: 'md',
  fontFamily: 'system-ui, -apple-system, "Segoe UI", Roboto, sans-serif',
});
