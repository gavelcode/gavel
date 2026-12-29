package listserverruns

import (
	"errors"
	"fmt"
	"strings"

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
	reason string
	cause  error
}

const refusalMarker = "status 403: Forbidden: "

func refusedBy(err error) error {
	if !errors.Is(err, ErrForbidden) {
		return err
	}
	reason := err.Error()
	if _, after, found := strings.Cut(reason, refusalMarker); found {
		reason = strings.TrimSuffix(after, ": "+ErrForbidden.Error())
	}
	return RefusedError{reason: reason, cause: err}
}

func (e RefusedError) Error() string { return e.cause.Error() }

func (e RefusedError) Unwrap() error { return e.cause }

func (e RefusedError) Reason() string { return e.reason }

func (e RefusedError) LacksPermission() bool {
	return strings.HasPrefix(e.reason, "this token may not ") || strings.HasPrefix(e.reason, "you may not ")
}
