// @ts-check
import { defineConfig } from 'astro/config';
import node from '@astrojs/node';
import react from '@astrojs/react';
import tailwindcss from '@tailwindcss/vite';

export default defineConfig({
  output: 'server',
  adapter: node({
    mode: 'standalone',
    bodySizeLimit: 64 * 1024,
  }),
  integrations: [react()],
  // Multi-tenant custom domains are resolved dynamically per request;
  // strict same-origin and Sec-Fetch-Site verification is enforced in src/middleware.ts.
  security: {
    checkOrigin: false,
  },
  vite: {
    plugins: [tailwindcss()],
  },
});
