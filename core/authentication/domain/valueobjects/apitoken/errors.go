package apitoken

import (
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalid           = failure.New("invalid api token", failure.Validation)
	ErrAlreadyRevoked    = fmt.Errorf("%w: token is already revoked", ErrInvalid)
	ErrOutlastsItsIssuer = failure.New("a token cannot outlast the token that issues it", failure.Forbidden)
	ErrScopeNotGrantable = failure.New("scope cannot be granted to this role", failure.Forbidden)
)

type ScopeNotHeldError struct {
	scope string
}

func (e *ScopeNotHeldError) Error() string {
	return fmt.Sprintf("this token cannot give the scope %s, because it does not have it", e.scope)
}

func (e *ScopeNotHeldError) Kind() failure.Kind { return failure.Forbidden }

func (e *ScopeNotHeldError) Is(target error) bool { return target == ErrScopeNotGrantable }

type ScopeNotForRoleError struct {
	role  string
	scope string
}

func NewScopeNotForRoleError(role, scope string) *ScopeNotForRoleError {
	return &ScopeNotForRoleError{role: role, scope: scope}
}

func (e *ScopeNotForRoleError) Error() string {
	return fmt.Sprintf("the role %s cannot give the scope %s", e.role, e.scope)
}

func (e *ScopeNotForRoleError) Kind() failure.Kind { return failure.Forbidden }

func (e *ScopeNotForRoleError) Is(target error) bool { return target == ErrScopeNotGrantable }

type OutlastsItsIssuerError struct {
	endsAt time.Time
}

func (e *OutlastsItsIssuerError) Error() string {
	return fmt.Sprintf("%s: it must end by %s", ErrOutlastsItsIssuer.Error(), e.endsAt.UTC().Format(time.RFC3339))
}

func (e *OutlastsItsIssuerError) Kind() failure.Kind { return failure.Forbidden }

func (e *OutlastsItsIssuerError) Is(target error) bool { return target == ErrOutlastsItsIssuer }
