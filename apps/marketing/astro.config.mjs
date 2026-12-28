// @ts-check
import { defineConfig } from 'astro/config';
import tailwindcss from '@tailwindcss/vite';

const envSite = typeof globalThis !== 'undefined' && 'process' in globalThis
  ? /** @type {{ process?: { env?: Record<string, string | undefined> } }} */ (globalThis).process?.env?.PUBLIC_SITE_URL
  : undefined;
const siteUrl = (envSite || 'https://arbah.tn').replace(/\/+$/, '');

export default defineConfig({
  site: siteUrl,
  output: 'static',
  trailingSlash: 'ignore',
  vite: {
    plugins: [tailwindcss()],
  },
});
