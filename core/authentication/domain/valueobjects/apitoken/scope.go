package apitoken

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Scope struct {
	value string
}

var (
	ScopeIngest      = Scope{value: "ingest"}
	ScopeRead        = Scope{value: "read"}
	ScopeAdmin       = Scope{value: "admin"}
	ScopeProjectSync = Scope{value: "project_sync"}
)

func NewScope(raw string) (Scope, error) {
	normalised := strings.ToLower(strings.TrimSpace(raw))
	switch normalised {
	case ScopeIngest.value:
		return ScopeIngest, nil
	case ScopeRead.value:
		return ScopeRead, nil
	case ScopeAdmin.value:
		return ScopeAdmin, nil
	case ScopeProjectSync.value:
		return ScopeProjectSync, nil
	case "":
		return Scope{}, fmt.Errorf("%w: scope must not be empty", ErrInvalid)
	default:
		return Scope{}, fmt.Errorf("%w: unknown scope %q", ErrInvalid, raw)
	}
}

func (s Scope) String() string { return s.value }

func (s Scope) Gives() user.Permissions {
	switch s.value {
	case ScopeRead.value:
		return user.NewPermissions(user.PermissionViewResults, user.PermissionReadForJudging)
	case ScopeIngest.value:
		return user.NewPermissions(user.PermissionSubmitResults, user.PermissionReadForJudging)
	case ScopeProjectSync.value:
		return user.NewPermissions(user.PermissionSyncProjects)
	case ScopeAdmin.value:
		return user.NewPermissions(
			user.PermissionViewResults, user.PermissionReadForJudging, user.PermissionAdministerProjects,
			user.PermissionManagePeople, user.PermissionManageOwnCredentials)
	default:
		return user.Permissions{}
	}
}

func (s Scope) GrantableTo(role user.Role) bool {
	given := s.Gives()
	return !given.IsEmpty() && given.AllIn(role.Permissions())
}

func (s Scope) Equal(other Scope) bool { return s.value == other.value }
