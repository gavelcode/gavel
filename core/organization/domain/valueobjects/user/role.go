package user

import (
	"fmt"
	"strings"
)

type Role struct {
	value string
}

func (role Role) IsZero() bool { return role.value == "" }

var (
	RoleAdmin      = Role{value: "admin"}
	RoleMaintainer = Role{value: "maintainer"}
	RoleViewer     = Role{value: "viewer"}
)

func NewRole(raw string) (Role, error) {
	normalised := strings.ToLower(strings.TrimSpace(raw))
	switch normalised {
	case RoleAdmin.value:
		return RoleAdmin, nil
	case RoleMaintainer.value:
		return RoleMaintainer, nil
	case RoleViewer.value:
		return RoleViewer, nil
	case "":
		return Role{}, fmt.Errorf("%w: role must not be empty", ErrInvalidUser)
	default:
		return Role{}, fmt.Errorf("%w: unknown role %q", ErrInvalidUser, raw)
	}
}

func (role Role) String() string { return role.value }

func (role Role) Equal(other Role) bool { return role.value == other.value }

func (role Role) IsAdmin() bool { return role.value == RoleAdmin.value }

func (role Role) Permissions() Permissions {
	switch role.value {
	case RoleViewer.value:
		return NewPermissions(PermissionViewResults, PermissionReadForJudging, PermissionManageOwnCredentials)
	case RoleMaintainer.value:
		return NewPermissions(PermissionViewResults, PermissionReadForJudging, PermissionManageOwnCredentials, PermissionSubmitResults)
	case RoleAdmin.value:
		return NewPermissions(AllPermissions()...)
	default:
		return Permissions{}
	}
}

func (role Role) May(permission Permission) bool { return role.Permissions().Contains(permission) }

func (role Role) CheckGivenBy(asker Permissions) error {
	if role.IsAdmin() {
		if !asker.Contains(PermissionMakeAdministrators) {
			return ErrNotAllowedToMakeAdministrators
		}
		return nil
	}
	if !asker.Contains(PermissionManagePeople) {
		return ErrNotAllowedToManagePeople
	}
	return nil
}
