package analysisplan

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidBridge          = failure.New("invalid bridge", failure.Validation)
	ErrInvalidPlan            = failure.New("invalid analysis plan", failure.Validation)
	ErrInvalidCoverageOptions = failure.New("invalid coverage options", failure.Validation)
)
