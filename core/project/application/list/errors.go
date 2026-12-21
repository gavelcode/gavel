package list

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid project list query", failure.Validation)
