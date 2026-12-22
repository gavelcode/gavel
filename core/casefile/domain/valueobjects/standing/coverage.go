package standing

import (
	"fmt"
	"math"
)

const maxPercent = 100

type Coverage struct {
	percent  float64
	measured bool
	files    []FileCoverage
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

func (coverage Coverage) Files() []FileCoverage { return copyFiles(coverage.files) }

func (coverage Coverage) IsMeasured() bool { return coverage.measured }

func copyFiles(source []FileCoverage) []FileCoverage {
	if len(source) == 0 {
		return nil
	}
	copied := make([]FileCoverage, len(source))
	copy(copied, source)
	return copied
}
