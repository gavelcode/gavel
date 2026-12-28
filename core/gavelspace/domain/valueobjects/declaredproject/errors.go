package declaredproject

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidDeclaration     = failure.New("invalid project declaration", failure.Validation)
	ErrDuplicateTargetPattern = failure.New("duplicate target pattern", failure.Conflict)
)
