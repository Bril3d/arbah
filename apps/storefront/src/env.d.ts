/// <reference types="astro/client" />

interface ImportMetaEnv {
  readonly API_BASE_URL?: string;
  readonly PUBLIC_API_BASE_URL?: string;
  readonly STOREFRONT_TRUST_FORWARDED_HOST?: string;
  readonly TRUSTED_PROXY_HOSTS?: string;
  readonly STOREFRONT_DEV_FALLBACK_HOST?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}

declare namespace App {
  interface Locals {
    urlLocale?: 'en' | 'fr' | 'ar' | null;
    basePathname?: string;
  }
}
