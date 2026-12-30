package apitoken

import (
	"strings"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Scopes []Scope

func (s Scopes) Contains(target Scope) bool {
	for _, sc := range s {
		if sc.Equal(target) {
			return true
		}
	}
	return false
}

func (s Scopes) GrantableTo(role user.Role) Scopes {
	kept := make(Scopes, 0, len(s))
	for _, sc := range s {
		if sc.GrantableTo(role) {
			kept = append(kept, sc)
		}
	}
	return kept
}

func (s Scopes) Give() user.Permissions {
	given := user.Permissions{}
	for _, sc := range s {
		given = given.Union(sc.Gives())
	}
	return given
}

func (s Scopes) Permit(role user.Role) user.Permissions {
	return s.GrantableTo(role).Give()
}

func (s Scopes) WhyNot(permission user.Permission) string {
	for _, held := range s {
		if held.Gives().Contains(permission) {
			return "the role of its owner does not allow it"
		}
	}
	var needed []string
	for _, scope := range []Scope{ScopeRead, ScopeIngest, ScopeProjectSync, ScopeAdmin} {
		if scope.Gives().Contains(permission) {
			needed = append(needed, scope.String())
		}
	}
	if len(needed) == 0 {
		return "no scope of a token gives it: sign in as an administrator to do it"
	}
	return "it needs the " + strings.Join(needed, " or ") + " scope"
}
