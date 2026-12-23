import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { VitePWA } from 'vite-plugin-pwa';

export default defineConfig({
  plugins: [
    react(),
    VitePWA({
      registerType: 'autoUpdate',
      // The server answers with one that has its own name and logo (docs/spec/web-ui.md).
      manifest: false,
      workbox: {
        navigateFallbackDenylist: [/^\/api\//, /^\/app-icon$/, /^\/app(\/|$)/],
        importScripts: ['/push-sw.js'],
        runtimeCaching: [],
        // The help is fetched when somebody reads it.
        globIgnores: ['**/node_modules/**/*', 'assets/help/**'],
      },
    }),
  ],
  build: {
    rolldownOptions: {
      output: {
        chunkFileNames: (c) => (c.moduleIds.some((id) => id.includes('/docs/')) ? 'assets/help/[name]-[hash].js' : 'assets/[name]-[hash].js'),
      },
    },
  },
  server: {
    fs: { allow: ['..'] },
    proxy: Object.fromEntries(['/api', '/app-icon', '/manifest.webmanifest'].map((p) => [p, { target: process.env.API_TARGET ?? 'http://localhost:8080', changeOrigin: false }])),
  },
  test: { environment: 'jsdom', include: ['src/**/*.test.{ts,tsx}'] },
});
