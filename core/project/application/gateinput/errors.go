package gateinput

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidInput = failure.New("invalid quality gate input", failure.Validation)
