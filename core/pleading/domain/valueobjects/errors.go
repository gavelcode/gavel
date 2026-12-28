package valueobjects

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidPleading = failure.New("invalid pleading", failure.Validation)
