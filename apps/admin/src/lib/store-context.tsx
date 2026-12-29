import React, { createContext, useContext, useEffect } from 'react';
import { useQuery } from '@tanstack/react-query';
import { adminApi } from './admin-api';
import { ApiError } from './api-client';
import { useAuth } from './auth-context';
import { canManageOwnership, canManageStore, canOperateStore } from './rbac';
import { rememberStore } from './store-registry';
import type { Store, StoreRole, UserStoreSummary } from './types';

interface StoreSessionValue {
  store: Store;
  role: StoreRole;
  canManage: boolean;
  canOperate: boolean;
  canOwn: boolean;
  tenantStores: UserStoreSummary[];
}

const StoreContext = createContext<StoreSessionValue | null>(null);

export function StoreProvider({
  storeId,
  children,
}: {
  storeId: string;
  children: (ctx: StoreSessionValue) => React.ReactNode;
}) {
  const { user } = useAuth();

  const storeQuery = useQuery({
    queryKey: ['store', storeId, 'detail'],
    queryFn: () => adminApi.getStore(storeId),
    enabled: Boolean(user && storeId),
    retry: false,
  });

  const store = storeQuery.data?.store ?? null;

  const membersQuery = useQuery({
    queryKey: ['store', storeId, 'members', 'role-probe'],
    queryFn: async () => {
      try {
        const res = await adminApi.listMembers(storeId);
        return res.members;
      } catch (err) {
        if (err instanceof ApiError && err.status === 403) {
          return null; // Caller has read/ops permission (staff), not store:manage.
        }
        throw err;
      }
    },
    enabled: Boolean(user && store),
    retry: false,
  });

  const accessibleStoresQuery = useQuery({
    queryKey: ['auth', 'stores', user?.id],
    queryFn: () => adminApi.listMyStores(),
    enabled: Boolean(user && store),
    staleTime: 30_000,
  });

  useEffect(() => {
    if (user && store) {
      rememberStore(user.id, store);
    }
  }, [user, store]);

  if (storeQuery.isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-background p-6">
        <div className="text-sm text-muted-foreground">Verifying store access…</div>
      </div>
    );
  }

  if (storeQuery.isError) {
    const err = storeQuery.error;
    const isForbidden = err instanceof ApiError && (err.status === 403 || err.status === 404);
    return (
      <div className="min-h-screen flex items-center justify-center bg-background p-6">
        <div className="max-w-md w-full rounded-lg border border-border bg-card p-6 space-y-3">
          <h1 className="text-base font-semibold text-foreground">
            {isForbidden ? 'Store access denied' : 'Unable to load store'}
          </h1>
          <p className="text-sm text-muted-foreground">
            {isForbidden
              ? 'You do not have verified membership for this store, or the store identifier is invalid.'
              : err instanceof Error
                ? err.message
                : 'An unexpected error occurred loading store details.'}
          </p>
          <div className="pt-2">
            <a
              href="/stores"
              className="inline-flex h-9 items-center justify-center rounded-md bg-primary px-4 text-sm font-medium text-primary-foreground hover:bg-primary/90"
            >
              Choose another store
            </a>
          </div>
        </div>
      </div>
    );
  }

  if (!store) {
    return null;
  }

  let resolvedRole: StoreRole = 'unknown';
  if (membersQuery.data === null) {
    resolvedRole = 'staff';
  } else if (Array.isArray(membersQuery.data) && user) {
    const meMember = membersQuery.data.find((m) => m.user_id === user.id);
    resolvedRole = meMember?.role ?? 'unknown';
  }

  const value: StoreSessionValue = {
    store,
    role: resolvedRole,
    canManage: canManageStore(resolvedRole),
    canOperate: canOperateStore(resolvedRole),
    canOwn: canManageOwnership(resolvedRole),
    tenantStores:
      accessibleStoresQuery.data?.stores && Array.isArray(accessibleStoresQuery.data.stores)
        ? accessibleStoresQuery.data.stores
        : [
            {
              ...store,
              tenant_name: store.name,
              tenant_slug: store.slug,
              tenant_status: 'active',
              role: resolvedRole === 'admin' || resolvedRole === 'staff' ? resolvedRole : 'owner',
            },
          ],
  };

  return <StoreContext.Provider value={value}>{children(value)}</StoreContext.Provider>;
}

export function useStoreSession(): StoreSessionValue {
  const ctx = useContext(StoreContext);
  if (!ctx) {
    throw new Error('useStoreSession must be used within StoreProvider');
  }
  return ctx;
}
