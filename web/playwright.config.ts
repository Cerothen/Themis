import { defineConfig } from '@playwright/test';

/**
 * The web app in a real browser against a real server with sample data, which the run makes for
 * itself. Needs ../dist/themis with the current web app inside (`make web server`).
 */
const port = 18992;
const binary = process.env.THEMIS_BINARY ?? '../dist/themis';
const data = `test-results/data-${process.pid}`;

export default defineConfig({
  testDir: 'e2e',
  outputDir: 'test-results/browser',
  timeout: 30_000,
  expect: { timeout: 5_000 },
  // One server and one signed-in person: tests in different files may not change the same thing.
  workers: 2,
  // The name and the pictures of the app show in every test, so what changes them runs last, by itself.
  projects: [
    { name: 'app', testIgnore: 'branding.spec.ts' },
    { name: 'branding', testMatch: 'branding.spec.ts', dependencies: ['app'] },
  ],
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    actionTimeout: 10_000,
    viewport: { width: 1280, height: 1000 },
    screenshot: 'only-on-failure',
    // The whole Chromium: its small headless build has no installing, no notifications and no page-hide messages.
    ...(process.env.CHROMIUM_PATH ? { launchOptions: { executablePath: process.env.CHROMIUM_PATH } } : { channel: 'chromium' }),
  },
  webServer: {
    command: `${binary} demo --data-dir ${data} && ${binary} serve --data-dir ${data}`,
    env: { THEMIS_LISTEN_ADDRESS: `127.0.0.1:${port}` },
    url: `http://127.0.0.1:${port}/healthz`,
    reuseExistingServer: false,
  },
});
