package valueobjects

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidProject = failure.New("invalid project", failure.Validation)
