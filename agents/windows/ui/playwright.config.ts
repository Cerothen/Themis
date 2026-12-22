import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: 'test', timeout: 90_000, workers: 3, fullyParallel: true, reporter: 'list', outputDir: 'test-results',
  use: { viewport: { width: 1280, height: 720 }, launchOptions: { executablePath: process.env.CHROMIUM_PATH || undefined, args: ['--autoplay-policy=no-user-gesture-required'] } },
});
