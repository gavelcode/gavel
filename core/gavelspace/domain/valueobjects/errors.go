package valueobjects

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidGavelspace      = failure.New("invalid gavelspace", failure.Validation)
	ErrDuplicateTargetPattern = failure.New("duplicate target pattern", failure.Conflict)
)
