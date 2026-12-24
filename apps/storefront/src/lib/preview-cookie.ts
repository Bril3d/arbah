export const THEME_PREVIEW_COOKIE = 'arbah_theme_preview';
export const THEME_PREVIEW_MAX_AGE = 900; // 15 minutes

export function isRequestHttps(request: Request): boolean {
  try {
    if (new URL(request.url).protocol === 'https:') {
      return true;
    }
  } catch {
    // Ignore invalid request URL fallback
  }

  const trustForwarded =
    (process.env['STOREFRONT_TRUST_FORWARDED_HOST'] ??
      import.meta.env?.STOREFRONT_TRUST_FORWARDED_HOST) === 'true';
  if (trustForwarded) {
    const proto = (request.headers.get('x-forwarded-proto') ?? '').trim().toLowerCase();
    return proto === 'https';
  }
  return false;
}

export function extractCookieValue(cookieHeader: string | null, cookieName: string): string | null {
  if (!cookieHeader) return null;
  const pairs = cookieHeader.split(';');
  for (const part of pairs) {
    const eqIdx = part.indexOf('=');
    if (eqIdx <= 0) continue;
    const key = part.slice(0, eqIdx).trim();
    if (key !== cookieName) continue;
    const rawVal = part.slice(eqIdx + 1).trim();
    if (!rawVal) return null;
    try {
      return decodeURIComponent(rawVal);
    } catch {
      return rawVal;
    }
  }
  return null;
}

export function serializeThemePreviewCookie(
  previewToken: string,
  isSecure: boolean,
  maxAgeSeconds = THEME_PREVIEW_MAX_AGE,
): string {
  const attrs = [
    `${THEME_PREVIEW_COOKIE}=${encodeURIComponent(previewToken)}`,
    'Path=/',
    'HttpOnly',
    'SameSite=Lax',
    `Max-Age=${Math.max(0, Math.trunc(maxAgeSeconds))}`,
  ];
  if (isSecure) {
    attrs.push('Secure');
  }
  return attrs.join('; ');
}

export function clearThemePreviewCookie(isSecure: boolean): string {
  const attrs = [
    `${THEME_PREVIEW_COOKIE}=`,
    'Path=/',
    'HttpOnly',
    'SameSite=Lax',
    'Max-Age=0',
  ];
  if (isSecure) {
    attrs.push('Secure');
  }
  return attrs.join('; ');
}
