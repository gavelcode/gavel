package list

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid casefile list query", failure.Validation)
