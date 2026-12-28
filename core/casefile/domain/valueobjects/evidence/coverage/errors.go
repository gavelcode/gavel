package coverage

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidLanguageStats = failure.New("invalid language coverage", failure.Validation)
	ErrInvalidContent       = failure.New("invalid coverage content", failure.Validation)
	ErrInvalidPatchContent  = failure.New("invalid new code coverage", failure.Validation)
)
