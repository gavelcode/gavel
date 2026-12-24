package qualitygate

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type ZeroTolerance struct{}

func NewZeroTolerance() ZeroTolerance {
	return ZeroTolerance{}
}

func (z ZeroTolerance) Equal(other Strategy) bool {
	_, ok := other.(ZeroTolerance)
	return ok
}

func (z ZeroTolerance) Evaluate(content evidence.Content) Outcome {
	fc, ok := content.(finding.Content)
	if !ok {
		return foreignEvidence(content)
	}
	count := len(fc.Findings())
	condition := verdict.AtMost("findings", float64(count), 0, verdict.UnitCount)
	if count == 0 {
		return NewOutcome(true, "", condition)
	}
	return NewOutcome(false, fmt.Sprintf("%d findings (max 0)", count), condition)
}
