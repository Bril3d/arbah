import type { APIRoute } from 'astro';
import { getSiteUrl, localePath, SUPPORTED_LOCALES } from '@/lib/site-config';

export const GET: APIRoute = () => {
  const site = getSiteUrl();
  const basePaths = ['/', '/themes/', '/pricing/', '/register/'];
  const urls = basePaths.flatMap((base) =>
    SUPPORTED_LOCALES.map((loc) => {
      const locUrl = `${site}${localePath(base, loc)}`;
      const alternates = [
        ...SUPPORTED_LOCALES.map(
          (alt) => `    <xhtml:link rel="alternate" hreflang="${alt}" href="${site}${localePath(base, alt)}" />`,
        ),
        `    <xhtml:link rel="alternate" hreflang="x-default" href="${site}${localePath(base, 'en')}" />`,
      ].join('\n');
      return `  <url>\n    <loc>${locUrl}</loc>\n${alternates}\n  </url>`;
    }),
  );

  const xml = `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${urls.join('\n')}\n</urlset>\n`;
  return new Response(xml, {
    headers: { 'Content-Type': 'application/xml; charset=utf-8' },
  });
};

