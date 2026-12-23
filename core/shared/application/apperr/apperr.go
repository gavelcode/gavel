package apperr

import "github.com/usegavel/gavel/core/shared/domain/failure"

type Kind int

const (
	Internal   Kind = Kind(failure.Internal)
	Validation Kind = Kind(failure.Validation)
	NotFound   Kind = Kind(failure.NotFound)
	Conflict   Kind = Kind(failure.Conflict)
	Forbidden  Kind = Kind(failure.Forbidden)
)

func Of(err error) Kind {
	return Kind(failure.Of(err))
}
