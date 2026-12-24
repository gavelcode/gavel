package qualitygate

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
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

func (m MinNewCodeCoverage) Equal(other Strategy) bool {
	o, ok := other.(MinNewCodeCoverage)
	if !ok {
		return false
	}
	return m.min == o.min
}

func (m MinNewCodeCoverage) Evaluate(content evidence.Content) Outcome {
	ncc, ok := content.(coverage.PatchContent)
	if !ok {
		return NewOutcome(true, "")
	}
	if ncc.CoverableLines() == 0 {
		return NewOutcome(true, "")
	}
	pct := ncc.Percent()
	condition := verdict.AtLeast("new code coverage", pct, m.min, verdict.UnitPercent)
	if condition.Passed() {
		return NewOutcome(true, "", condition)
	}
	detail := fmt.Sprintf("%.1f%% new code coverage (min %.1f%%)", pct, m.min)
	if unmeasured := ncc.UnmeasuredFiles(); len(unmeasured) > 0 {
		detail += "; not measured: " + namedFiles(unmeasured)
	}
	return NewOutcome(false, detail, condition)
}

func namedFiles(files []string) string {
	if len(files) <= maxNamedFiles {
		return strings.Join(files, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(files[:maxNamedFiles], ", "), len(files)-maxNamedFiles)
}
