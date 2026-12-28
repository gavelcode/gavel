package searchfindings

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid finding query", failure.Validation)
