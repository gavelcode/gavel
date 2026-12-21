package license

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidDependency = failure.New("invalid dependency license", failure.Validation)
)
