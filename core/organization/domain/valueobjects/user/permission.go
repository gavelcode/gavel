package user

import (
	"fmt"
	"slices"
	"strings"
)

type Permission struct {
	value string
	words string
}

var (
	PermissionViewResults          = Permission{value: "view_results", words: "view results"}
	PermissionReadForJudging       = Permission{value: "read_for_judging", words: "read what is needed to judge a run"}
	PermissionSubmitResults        = Permission{value: "submit_results", words: "submit results"}
	PermissionSyncProjects         = Permission{value: "sync_projects", words: "keep projects in step with their configuration"}
	PermissionAdministerProjects   = Permission{value: "administer_projects", words: "administer projects and gavelspaces"}
	PermissionManagePeople         = Permission{value: "manage_people", words: "manage people"}
	PermissionMakeAdministrators   = Permission{value: "make_administrators", words: "make somebody an administrator"}
	PermissionManageOwnCredentials = Permission{value: "manage_own_credentials", words: "manage one's own credentials"}
)

func AllPermissions() []Permission {
	return []Permission{
		PermissionViewResults,
		PermissionReadForJudging,
		PermissionSubmitResults,
		PermissionSyncProjects,
		PermissionAdministerProjects,
		PermissionManagePeople,
		PermissionMakeAdministrators,
		PermissionManageOwnCredentials,
	}
}

func NewPermission(raw string) (Permission, error) {
	normalised := strings.ToLower(strings.TrimSpace(raw))
	for _, known := range AllPermissions() {
		if known.value == normalised {
			return known, nil
		}
	}
	if normalised == "" {
		return Permission{}, fmt.Errorf("%w: permission must not be empty", ErrInvalidUser)
	}
	return Permission{}, fmt.Errorf("%w: unknown permission %q", ErrInvalidUser, raw)
}

func (permission Permission) String() string { return permission.value }

func (permission Permission) Words() string { return permission.words }

func (permission Permission) Equal(other Permission) bool { return permission.value == other.value }

type Permissions struct {
	listed []Permission
}

func NewPermissions(permissions ...Permission) Permissions {
	listed := make([]Permission, 0, len(permissions))
	for _, known := range AllPermissions() {
		if slices.Contains(permissions, known) {
			listed = append(listed, known)
		}
	}
	return Permissions{listed: listed}
}

func PermissionsNamed(names []string) Permissions {
	known := make([]Permission, 0, len(names))
	for _, name := range names {
		if permission, err := NewPermission(name); err == nil {
			known = append(known, permission)
		}
	}
	return NewPermissions(known...)
}

func (permissions Permissions) Contains(permission Permission) bool {
	return slices.Contains(permissions.listed, permission)
}

func (permissions Permissions) Within(limit Permissions) Permissions {
	kept := make([]Permission, 0, len(permissions.listed))
	for _, permission := range permissions.listed {
		if limit.Contains(permission) {
			kept = append(kept, permission)
		}
	}
	return Permissions{listed: kept}
}

func (permissions Permissions) AllIn(limit Permissions) bool {
	return !slices.ContainsFunc(permissions.listed, func(permission Permission) bool { return !limit.Contains(permission) })
}

func (permissions Permissions) Union(other Permissions) Permissions {
	return NewPermissions(append(slices.Clone(permissions.listed), other.listed...)...)
}

func (permissions Permissions) Strings() []string {
	out := make([]string, 0, len(permissions.listed))
	for _, permission := range permissions.listed {
		out = append(out, permission.value)
	}
	return out
}

func (permissions Permissions) IsEmpty() bool { return len(permissions.listed) == 0 }
