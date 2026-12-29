package qualitygate

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type MinPercentage struct {
	min float64
}

func NewMinPercentage(min float64) (MinPercentage, error) {
	if min < 0 || min > 100 {
		return MinPercentage{}, fmt.Errorf("%w: min must be between 0 and 100", ErrInvalidStrategy)
	}
	return MinPercentage{min: min}, nil
}

func (m MinPercentage) Min() float64 { return m.min }

func (m MinPercentage) Evaluate(content evidence.Content) Outcome {
	measured, ok := content.(coverage.Content)
	if !ok {
		return foreignEvidence(content)
	}
	pct := measured.Percent()
	condition := verdict.AtLeast("coverage", pct, m.min, verdict.UnitPercent)
	if condition.Passed() {
		return NewOutcome(true, "", condition)
	}
	detail := condition.MeasuredText() + " coverage (min " + condition.LimitText() + ")"
	if untested := measured.UntestedFiles(); len(untested) > 0 {
		detail += "; no coverage was recorded for: " + namedFiles(untested)
	}
	return NewOutcome(false, detail, condition)
}
