package identity

import (
	"fmt"
	"strings"
)

// Role represents a user's store-scoped authorization role.
type Role string

const (
	// RoleOwner grants full store administration including ownership-sensitive actions.
	RoleOwner Role = "owner"
	// RoleAdmin grants store management permissions excluding ownership-sensitive actions.
	RoleAdmin Role = "admin"
	// RoleStaff grants restricted operational access.
	RoleStaff Role = "staff"
)

// Permission identifies a store-scoped capability checked by RBAC.
type Permission string

const (
	// PermStoreRead allows reading store-scoped resources.
	PermStoreRead Permission = "store:read"
	// PermStoreOperations allows restricted day-to-day operational actions.
	PermStoreOperations Permission = "store:operations"
	// PermStoreManage allows configuring store settings, domains, and non-owner memberships.
	PermStoreManage Permission = "store:manage"
	// PermStoreOwnership allows ownership-sensitive actions such as transfer, billing ownership, or deletion.
	PermStoreOwnership Permission = "store:ownership"
)

var rolePermissions = map[Role]map[Permission]bool{
	RoleOwner: {
		PermStoreRead:       true,
		PermStoreOperations: true,
		PermStoreManage:     true,
		PermStoreOwnership:  true,
	},
	RoleAdmin: {
		PermStoreRead:       true,
		PermStoreOperations: true,
		PermStoreManage:     true,
	},
	RoleStaff: {
		PermStoreRead:       true,
		PermStoreOperations: true,
	},
}

// ParseRole validates and normalizes a store membership role string.
func ParseRole(raw string) (Role, error) {
	role := Role(strings.ToLower(strings.TrimSpace(raw)))
	if _, ok := rolePermissions[role]; !ok {
		return "", fmt.Errorf("%w: unsupported role", ErrForbidden)
	}
	return role, nil
}

// HasPermission checks whether role grants perm according to the store RBAC matrix.
func HasPermission(role Role, perm Permission) bool {
	perms, ok := rolePermissions[role]
	if !ok {
		return false
	}
	return perms[perm]
}

func normalizeUUIDString(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if len(s) != 36 || s == "00000000-0000-0000-0000-000000000000" {
		return "", false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return "", false
			}
		default:
			isDigit := c >= '0' && c <= '9'
			isHex := c >= 'a' && c <= 'f'
			if !isDigit && !isHex {
				return "", false
			}
		}
	}
	return s, true
}
