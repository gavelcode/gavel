package listserverruns

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidQuery = failure.New("invalid listserverruns query", failure.Validation)
	ErrForbidden    = failure.New("the server refused the token", failure.Forbidden)
)
