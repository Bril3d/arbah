import type { Store } from './types';

export interface KnownStoreRef {
  id: string;
  tenant_id: string;
  name: string;
  slug: string;
  currency_code: string;
}

const KNOWN_STORES_KEY = 'arbah_admin_known_stores';

/**
 * Stores ONLY non-secret store identifier references (never tokens, secrets, or permissions)
 * so merchants can switch quickly between stores they belong to, since the backend does not
 * yet provide a global GET /me/stores endpoint. Authorization is always verified server-side.
 */
export function loadKnownStores(userId: string): KnownStoreRef[] {
  if (typeof window === 'undefined' || !userId) return [];
  try {
    const raw = window.localStorage.getItem(`${KNOWN_STORES_KEY}:${userId}`);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as unknown;
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (x): x is KnownStoreRef =>
        Boolean(x && typeof x === 'object' && typeof (x as KnownStoreRef).id === 'string'),
    );
  } catch {
    return [];
  }
}

export function rememberStore(userId: string, store: Store): KnownStoreRef[] {
  const existing = loadKnownStores(userId);
  const next: KnownStoreRef = {
    id: store.id,
    tenant_id: store.tenant_id,
    name: store.name,
    slug: store.slug,
    currency_code: store.currency_code,
  };
  const merged = [next, ...existing.filter((s) => s.id !== store.id)].slice(0, 20);
  if (typeof window !== 'undefined' && userId) {
    try {
      window.localStorage.setItem(`${KNOWN_STORES_KEY}:${userId}`, JSON.stringify(merged));
    } catch {
      // Ignore storage quota errors cleanly.
    }
  }
  return merged;
}

export function forgetStore(userId: string, storeId: string): KnownStoreRef[] {
  const filtered = loadKnownStores(userId).filter((s) => s.id !== storeId);
  if (typeof window !== 'undefined' && userId) {
    try {
      window.localStorage.setItem(`${KNOWN_STORES_KEY}:${userId}`, JSON.stringify(filtered));
    } catch {
      // Ignore storage errors cleanly.
    }
  }
  return filtered;
}
