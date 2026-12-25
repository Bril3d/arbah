import { describe, expect, it } from 'vitest';
import {
  canManageOwnership,
  canManageStore,
  canOperateStore,
  hasPermission,
} from './rbac';

describe('Store RBAC helpers', () => {
  it('grants full permissions to owner', () => {
    expect(hasPermission('owner', 'store:read')).toBe(true);
    expect(canOperateStore('owner')).toBe(true);
    expect(canManageStore('owner')).toBe(true);
    expect(canManageOwnership('owner')).toBe(true);
  });

  it('grants operational and management permissions to admin, excluding ownership', () => {
    expect(hasPermission('admin', 'store:read')).toBe(true);
    expect(canOperateStore('admin')).toBe(true);
    expect(canManageStore('admin')).toBe(true);
    expect(canManageOwnership('admin')).toBe(false);
  });

  it('restricts staff to read and operational actions only', () => {
    expect(hasPermission('staff', 'store:read')).toBe(true);
    expect(canOperateStore('staff')).toBe(true);
    expect(canManageStore('staff')).toBe(false);
    expect(canManageOwnership('staff')).toBe(false);
  });

  it('treats unknown role conservatively as read/operations only', () => {
    expect(hasPermission('unknown', 'store:read')).toBe(true);
    expect(canOperateStore('unknown')).toBe(true);
    expect(canManageStore('unknown')).toBe(false);
    expect(canManageOwnership('unknown')).toBe(false);
  });
});
