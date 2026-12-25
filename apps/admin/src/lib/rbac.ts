import type { StoreRole } from './types';

export type StorePermission =
  | 'store:read'
  | 'store:operations'
  | 'store:manage'
  | 'store:ownership';

const ROLE_PERMISSIONS: Record<'owner' | 'admin' | 'staff', ReadonlySet<StorePermission>> = {
  owner: new Set(['store:read', 'store:operations', 'store:manage', 'store:ownership']),
  admin: new Set(['store:read', 'store:operations', 'store:manage']),
  staff: new Set(['store:read', 'store:operations']),
};

/**
 * Mirrors server-side RBAC in services/api/internal/modules/identity/rbac.go for UI hints.
 * Backend authorization remains strictly authoritative.
 */
export function hasPermission(role: StoreRole, perm: StorePermission): boolean {
  if (role === 'unknown') {
    // Unknown happens when GET /members returned 403 (caller lacks store:manage).
    // That caller is at most staff (store:read + store:operations if store GET succeeded).
    return perm === 'store:read' || perm === 'store:operations';
  }
  return ROLE_PERMISSIONS[role]?.has(perm) ?? false;
}

export function canManageStore(role: StoreRole): boolean {
  return hasPermission(role, 'store:manage');
}

export function canOperateStore(role: StoreRole): boolean {
  return hasPermission(role, 'store:operations');
}

export function canManageOwnership(role: StoreRole): boolean {
  return hasPermission(role, 'store:ownership');
}
