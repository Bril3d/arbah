package identity_test

import (
	"testing"

	"github.com/Bril3d/arbah/services/api/internal/modules/identity"
)

func TestRolePermissionMatrix(t *testing.T) {
	tests := []struct {
		role identity.Role
		perm identity.Permission
		want bool
	}{
		// Owner: all permissions.
		{identity.RoleOwner, identity.PermStoreRead, true},
		{identity.RoleOwner, identity.PermStoreOperations, true},
		{identity.RoleOwner, identity.PermStoreManage, true},
		{identity.RoleOwner, identity.PermStoreOwnership, true},
		// Admin: management + operations + read, NO ownership.
		{identity.RoleAdmin, identity.PermStoreRead, true},
		{identity.RoleAdmin, identity.PermStoreOperations, true},
		{identity.RoleAdmin, identity.PermStoreManage, true},
		{identity.RoleAdmin, identity.PermStoreOwnership, false},
		// Staff: read + operations only, NO store management or ownership.
		{identity.RoleStaff, identity.PermStoreRead, true},
		{identity.RoleStaff, identity.PermStoreOperations, true},
		{identity.RoleStaff, identity.PermStoreManage, false},
		{identity.RoleStaff, identity.PermStoreOwnership, false},
		// Unknown role: fails closed.
		{identity.Role("unknown"), identity.PermStoreRead, false},
	}

	for _, tc := range tests {
		if got := identity.HasPermission(tc.role, tc.perm); got != tc.want {
			t.Errorf("HasPermission(%q, %q) = %v, want %v", tc.role, tc.perm, got, tc.want)
		}
	}

	for _, valid := range []string{"owner", "ADMIN", " staff "} {
		if _, err := identity.ParseRole(valid); err != nil {
			t.Errorf("ParseRole(%q) unexpected error: %v", valid, err)
		}
	}
	if _, err := identity.ParseRole("superadmin"); err == nil {
		t.Error("expected ParseRole(superadmin) to fail")
	}
}
