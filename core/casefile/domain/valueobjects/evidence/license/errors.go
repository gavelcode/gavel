package license

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidDependency = failure.New("invalid dependency license", failure.Validation)
)
