package qualitygate

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/namedlist"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

const maxNamedFiles = 3

type MinNewCodeCoverage struct {
	min float64
}

func NewMinNewCodeCoverage(min float64) (MinNewCodeCoverage, error) {
	if min < 0 || min > 100 {
		return MinNewCodeCoverage{}, fmt.Errorf("%w: min must be between 0 and 100", ErrInvalidStrategy)
	}
	return MinNewCodeCoverage{min: min}, nil
}

func (m MinNewCodeCoverage) Min() float64 { return m.min }

func (m MinNewCodeCoverage) Evaluate(content evidence.Content) Outcome {
	ncc, ok := content.(coverage.PatchContent)
	if !ok {
		return foreignEvidence(content)
	}
	if ncc.CoverableLines() == 0 {
		return NewOutcome(true, "")
	}
	pct := ncc.Percent()
	condition := verdict.AtLeast("new code coverage", pct, m.min, verdict.UnitPercent)
	if condition.Passed() {
		return NewOutcome(true, "", condition)
	}
	detail := condition.MeasuredText() + " new code coverage (min " + condition.LimitText() + ")"
	if unmeasured := ncc.UnmeasuredFiles(); len(unmeasured) > 0 {
		detail += "; not measured: " + namedFiles(unmeasured)
	}
	if uncovered := ncc.UncoveredFiles(); len(uncovered) > 0 {
		detail += "; new lines not covered in: " + namedFiles(uncovered)
	}
	return NewOutcome(false, detail, condition)
}

func namedFiles(files []string) string {
	return namedlist.New(files).Summary(maxNamedFiles, ", ")
}
