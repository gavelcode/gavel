package baseline

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidBaseline    = failure.New("invalid baseline", failure.Validation)
	ErrBaselineNotFound   = failure.New("baseline not found", failure.NotFound)
	ErrConcurrentUpdate   = failure.New("baseline was changed concurrently", failure.Conflict)
	ErrBaselineUnreadable = failure.New("baseline files cannot be read", failure.Validation)
)
