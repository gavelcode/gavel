package language

import "github.com/usegavel/gavel/core/domain/shared/failure"

var ErrInvalidLanguage = failure.New("invalid language", failure.Validation)
