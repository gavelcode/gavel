package apitoken

import "github.com/usegavel/gavel/core/iam/domain/valueobjects/user"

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
