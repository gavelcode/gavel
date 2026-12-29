package standing

import (
	"fmt"
	"math"

	"github.com/usegavel/gavel/core/platform/domain/percent"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const maxPercent = 100

type Coverage struct {
	percent  float64
	measured bool
	files    []FileCoverage
	detailed bool
	scope    projectvo.Scope
}

func NewCoverage(percent float64, files []FileCoverage) (Coverage, error) {
	if math.IsNaN(percent) || percent < 0 || percent > maxPercent {
		return Coverage{}, fmt.Errorf("%w: coverage percent %v must be between 0 and 100", ErrInvalidStanding, percent)
	}
	return Coverage{percent: percent, measured: true, files: copyFiles(files)}, nil
}

func Unmeasured() Coverage { return Coverage{} }

func (coverage Coverage) Percent() (float64, bool) {
	if !coverage.measured {
		return 0, false
	}
	return coverage.percent, true
}

func (coverage Coverage) MeasuredOver(scope projectvo.Scope) Coverage {
	coverage.scope = scope
	return coverage
}

func (coverage Coverage) WithFiles(files []FileCoverage) (Coverage, error) {
	if !coverage.measured {
		return Coverage{}, fmt.Errorf("%w: a coverage nobody measured has no files", ErrInvalidStanding)
	}
	coverage.files = copyFiles(files)
	return coverage, nil
}

func (coverage Coverage) HasFiles() bool { return coverage.detailed || len(coverage.files) > 0 }

func (coverage Coverage) KnownToHaveFiles() Coverage {
	coverage.detailed = coverage.measured
	return coverage
}

func (coverage Coverage) Scope() (projectvo.Scope, bool) {
	return coverage.scope, !coverage.scope.Pattern().IsZero()
}

func (coverage Coverage) Files() []FileCoverage { return copyFiles(coverage.files) }

func (coverage Coverage) ChangeFrom(previous Coverage) (float64, bool) {
	if !coverage.measured || !previous.measured || coverage.MeasuredOverAnotherScopeThan(previous) {
		return 0, false
	}
	return percent.Figure(coverage.percent).Minus(percent.Figure(previous.percent)).Float(), true
}

func (coverage Coverage) MeasuredOverAnotherScopeThan(other Coverage) bool {
	scope, scopeKnown := coverage.Scope()
	otherScope, otherKnown := other.Scope()
	return scopeKnown && otherKnown && !scope.Equal(otherScope)
}

func (coverage Coverage) IsMeasured() bool { return coverage.measured }

func copyFiles(source []FileCoverage) []FileCoverage {
	if len(source) == 0 {
		return nil
	}
	copied := make([]FileCoverage, len(source))
	copy(copied, source)
	return copied
}
