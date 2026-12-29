package valueobjects

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidServer = failure.New("invalid server", failure.Validation)
