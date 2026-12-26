import { createHash } from 'node:crypto';
import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';
import { VitePWA } from 'vite-plugin-pwa';

/** Marks the page with the version of its files, whose names carry their hashes. The server reads it there (webui.go). */
const webBuild: Plugin = {
  name: 'web-build',
  transformIndexHtml: {
    order: 'post',
    handler(html, { bundle }) {
      if (!bundle) return;
      const content = createHash('sha256').update(html).update(Object.keys(bundle).sort().join('\n')).digest('hex').slice(0, 16);
      return [{ tag: 'meta', attrs: { name: 'web-build', content }, injectTo: 'head' }];
    },
  },
};

export default defineConfig({
  plugins: [
    react(),
    webBuild,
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
