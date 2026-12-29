package gavelspace

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidGavelspace = failure.New("invalid gavelspace", failure.Validation)
