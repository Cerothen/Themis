import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { VitePWA } from 'vite-plugin-pwa';

export default defineConfig({
  plugins: [
    react(),
    VitePWA({
      registerType: 'autoUpdate',
      // Branding comes from the server at runtime; the manifest stays neutral.
      manifest: {
        name: 'Family devices',
        short_name: 'Devices',
        theme_color: '#1a1b1e',
        background_color: '#1a1b1e',
        display: 'standalone',
        start_url: '/',
        icons: [{ src: '/icon.svg', sizes: 'any', type: 'image/svg+xml', purpose: 'any' }],
      },
      workbox: {
        navigateFallbackDenylist: [/^\/api\//, /^\/app(\/|$)/],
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
    proxy: { '/api': { target: process.env.API_TARGET ?? 'http://localhost:8080', changeOrigin: false } },
  },
  test: { environment: 'jsdom', include: ['src/**/*.test.{ts,tsx}'] },
});
