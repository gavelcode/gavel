package searchprojects

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid project query", failure.Validation)
