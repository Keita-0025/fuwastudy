import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';
import { VitePWA } from 'vite-plugin-pwa';

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    VitePWA({
      registerType: 'autoUpdate',
      includeAssets: [
        'app-icon.svg',
        'mascots/mascot-sky.jpg',
        'mascots/mascot-pink.jpg',
        'mascots/mascot-lavender.jpg',
      ],
      manifest: {
        name: 'ふわスタ — ゆめかわ まほうの おへや',
        short_name: 'ふわスタ',
        description: 'まいにち ひらきたくなる かわいい まなびと おへやデコ',
        theme_color: '#ffe8f3',
        background_color: '#fff8fc',
        display: 'standalone',
        icons: [
          {
            src: '/app-icon.svg',
            sizes: '512x512',
            type: 'image/svg+xml',
            purpose: 'any maskable',
          },
        ],
      },
      workbox: {
        navigateFallbackDenylist: [
          /^\/api\//,
          /^\/internal\//,
          /^\/healthz(?:\/|$)/,
          /^\/content\//,
        ],
        runtimeCaching: [
          {
            urlPattern: ({ sameOrigin, url }) =>
              sameOrigin &&
              (url.pathname.startsWith('/api/') ||
                url.pathname.startsWith('/internal/') ||
                url.pathname === '/healthz'),
            handler: 'NetworkOnly',
          },
        ],
      },
    }),
  ],
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/content': 'http://localhost:8080',
      '/healthz': 'http://localhost:8080',
      '/internal': 'http://localhost:8080',
    },
  },
});
