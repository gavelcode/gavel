package gatepolicy

import "github.com/usegavel/gavel/core/domain/shared/failure"

var (
	ErrInvalidRule   = failure.New("invalid gate policy rule", failure.Validation)
	ErrInvalidPolicy = failure.New("invalid gate policy", failure.Validation)
)
