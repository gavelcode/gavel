package aggregates

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrPleadingNotFound = failure.New("pleading not found", failure.NotFound)
	ErrNumberTaken      = failure.New("a pleading with that number already exists in the project", failure.Conflict)
	ErrConcurrentUpdate = failure.New("pleading was changed concurrently", failure.Conflict)
)
