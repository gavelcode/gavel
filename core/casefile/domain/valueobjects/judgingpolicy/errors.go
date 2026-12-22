package judgingpolicy

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidPolicy = failure.New("invalid judging policy", failure.Validation)
