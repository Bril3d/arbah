import type { APIRoute } from 'astro';
import { getSiteUrl } from '@/lib/site-config';

export const GET: APIRoute = () => {
  const site = getSiteUrl();
  const body = `User-agent: *\nAllow: /\nSitemap: ${site}/sitemap.xml\n`;
  return new Response(body, {
    headers: { 'Content-Type': 'text/plain; charset=utf-8' },
  });
};
