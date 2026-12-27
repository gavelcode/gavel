package apitoken

import (
	"time"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/user"
)

type Authority struct {
	permissions user.Permissions
	endsAt      time.Time
}

func NewAuthority(permissions user.Permissions, endsAt time.Time) Authority {
	return Authority{permissions: permissions, endsAt: endsAt}
}

func (a Authority) Admits(scopes Scopes, requestedEnd time.Time) error {
	for _, scope := range scopes {
		given := scope.Gives()
		if given.IsEmpty() || !given.AllIn(a.permissions) {
			return &ScopeNotHeldError{scope: scope.String()}
		}
	}
	if a.endsAt.IsZero() {
		return nil
	}
	if requestedEnd.IsZero() || requestedEnd.After(a.endsAt) {
		return &OutlastsItsIssuerError{endsAt: a.endsAt}
	}
	return nil
}
