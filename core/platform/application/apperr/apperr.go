package apperr

import (
	"errors"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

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

func ReasonOf(err error) (Kind, string, bool) {
	var classified interface {
		error
		Kind() failure.Kind
	}
	if !errors.As(err, &classified) {
		return Internal, "", false
	}
	return Kind(classified.Kind()), classified.Error(), true
}
