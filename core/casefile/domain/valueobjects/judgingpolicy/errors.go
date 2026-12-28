package judgingpolicy

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidPolicy = failure.New("invalid judging policy", failure.Validation)
