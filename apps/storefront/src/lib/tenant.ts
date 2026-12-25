const HOST_CHAR_RE = /^[a-z0-9.-]+$/;

export interface HostResolutionInput {
  hostHeader: string | null;
  forwardedHostHeader: string | null;
  trustForwardedHost: boolean;
  isDevMode: boolean;
  devFallbackHost?: string | null;
}

/**
 * Extracts and validates the authoritative storefront hostname from an incoming HTTP request.
 * Never reads tenant_id, store_id, or domain query overrides.
 */
export function resolveRequestHostname(input: HostResolutionInput): string | null {
  let raw = (input.hostHeader ?? '').trim();
  if (input.trustForwardedHost && input.forwardedHostHeader) {
    const fwd = input.forwardedHostHeader.trim();
    if (!fwd || fwd.includes(',')) {
      return null;
    }
    raw = fwd;
  }

  if (!raw || /[\s,/\\@?#]/.test(raw)) {
    return null;
  }

  // Strip port carefully; reject bracketed IPv6 or malformed colons.
  let hostname = raw;
  if (raw.includes(':')) {
    if (raw.startsWith('[')) {
      return null;
    }
    const parts = raw.split(':');
    if (parts.length !== 2 || !parts[0] || !/^\d+$/.test(parts[1] ?? '')) {
      return null;
    }
    hostname = parts[0];
  }

  hostname = hostname.toLowerCase().replace(/\.$/, '');

  // Optional local convenience ONLY in explicit development mode when accessing localhost/127.0.0.1 directly.
  if ((hostname === 'localhost' || hostname === '127.0.0.1') && input.isDevMode && input.devFallbackHost) {
    hostname = input.devFallbackHost.trim().toLowerCase().replace(/\.$/, '');
  }

  if (!hostname || hostname.length > 253 || !HOST_CHAR_RE.test(hostname)) {
    return null;
  }
  if (hostname.startsWith('.') || hostname.endsWith('.') || hostname.includes('..')) {
    return null;
  }

  const labels = hostname.split('.');
  if (labels.length < 2) {
    return null;
  }
  for (const label of labels) {
    if (!label || label.length > 63 || label.startsWith('-') || label.endsWith('-')) {
      return null;
    }
  }
  const tld = labels[labels.length - 1] ?? '';
  if (/^\d+$/.test(tld)) {
    return null;
  }

  return hostname;
}

export function extractValidatedHost(request: Request): string | null {
  const trustForwarded =
    (process.env['STOREFRONT_TRUST_FORWARDED_HOST'] ?? import.meta.env?.STOREFRONT_TRUST_FORWARDED_HOST) === 'true';
  const isDev =
    process.env['NODE_ENV'] === 'development' || Boolean(import.meta.env?.DEV);
  const fallback =
    process.env['STOREFRONT_DEV_FALLBACK_HOST'] ?? import.meta.env?.STOREFRONT_DEV_FALLBACK_HOST ?? null;

  return resolveRequestHostname({
    hostHeader: request.headers.get('host'),
    forwardedHostHeader: request.headers.get('x-forwarded-host'),
    trustForwardedHost: trustForwarded,
    isDevMode: isDev,
    devFallbackHost: fallback,
  });
}

/**
 * Verifies same-origin for browser state-changing requests against the derived incoming request origin.
 */
export function verifyRequestOrigin(request: Request, validatedHost: string): boolean {
  const origin = request.headers.get('origin');
  if (!origin) {
    return true;
  }
  try {
    const parsed = new URL(origin);
    const originHost = parsed.hostname.toLowerCase();
    return originHost === validatedHost;
  } catch {
    return false;
  }
}
