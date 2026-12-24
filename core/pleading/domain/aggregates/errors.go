package aggregates

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidTransition = failure.New("invalid pleading status transition", failure.Conflict)

var ErrPleadingNotFound = failure.New("pleading not found", failure.NotFound)
