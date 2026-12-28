package searchcasefiles

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid case file query", failure.Validation)
