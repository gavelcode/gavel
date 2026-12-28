package getbaseline

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid project getbaseline query", failure.Validation)
