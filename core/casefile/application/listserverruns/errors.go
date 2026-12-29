package listserverruns

import (
	"errors"
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidQuery     = failure.New("invalid listserverruns query", failure.Validation)
	ErrForbidden        = failure.New("the server refused the token", failure.Forbidden)
	ErrNotAuthenticated = failure.New("the server does not know who asks", failure.Forbidden)
)

type NoDefaultBranchError struct {
	Project string
}

func (e NoDefaultBranchError) Error() string {
	return fmt.Sprintf("the server has no default branch for project %s", e.Project)
}

type RefusedError struct {
	reason  string
	missing bool
	cause   error
}

type refusal interface {
	Reason() string
	MissingPermission() bool
}

func refusedBy(err error) error {
	if !errors.Is(err, ErrForbidden) {
		return err
	}
	var refused refusal
	if !errors.As(err, &refused) {
		return RefusedError{reason: err.Error(), cause: err}
	}
	return RefusedError{reason: refused.Reason(), missing: refused.MissingPermission(), cause: err}
}

func (e RefusedError) Error() string { return e.cause.Error() }

func (e RefusedError) Unwrap() error { return e.cause }

func (e RefusedError) Reason() string { return e.reason }

func (e RefusedError) LacksPermission() bool { return e.missing }
