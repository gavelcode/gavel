package gateinput

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidInput = failure.New("invalid quality gate input", failure.Validation)
