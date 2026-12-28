package language

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidLanguage = failure.New("invalid language", failure.Validation)
