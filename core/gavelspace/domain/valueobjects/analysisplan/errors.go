package analysisplan

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
)

var (
	ErrInvalidBridge          = failure.New("invalid bridge", failure.Validation)
	ErrInvalidPlan            = failure.New("invalid analysis plan", failure.Validation)
	ErrInvalidCoverageOptions = failure.New("invalid coverage options", failure.Validation)
)

type LanguageWithoutToolsError struct{ language string }

func (e LanguageWithoutToolsError) Error() string {
	return fmt.Sprintf("language %q must list at least one tool", e.language)
}

func (e LanguageWithoutToolsError) Kind() failure.Kind { return failure.Validation }
