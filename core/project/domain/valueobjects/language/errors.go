package language

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidLanguage = failure.New("invalid language", failure.Validation)
