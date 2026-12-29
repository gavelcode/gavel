package listserverruns

import (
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
