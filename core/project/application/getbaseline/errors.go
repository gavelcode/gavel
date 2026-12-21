package getbaseline

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid project getbaseline query", failure.Validation)
