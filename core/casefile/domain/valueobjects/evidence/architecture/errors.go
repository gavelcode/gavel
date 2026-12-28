package architecture

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidViolation       = failure.New("invalid architecture violation", failure.Validation)
	ErrInvalidLayerDependency = failure.New("invalid layer dependency", failure.Validation)
)
