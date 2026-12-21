package valueobjects

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidPleading = failure.New("invalid pleading", failure.Validation)

var ErrInvalidStatus = failure.New("invalid pleading status", failure.Validation)
