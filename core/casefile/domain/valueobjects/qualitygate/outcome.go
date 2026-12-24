package qualitygate

import (
	"fmt"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type Outcome struct {
	passed     bool
	detail     string
	conditions []verdict.Condition
}

func NewOutcome(passed bool, detail string, conditions ...verdict.Condition) Outcome {
	copied := make([]verdict.Condition, len(conditions))
	copy(copied, conditions)
	return Outcome{passed: passed, detail: detail, conditions: copied}
}

func (r Outcome) Passed() bool {
	return r.passed
}

func (r Outcome) Detail() string {
	return r.detail
}

func (r Outcome) Conditions() []verdict.Condition {
	copied := make([]verdict.Condition, len(r.conditions))
	copy(copied, r.conditions)
	return copied
}

func foreignEvidence(content evidence.Content) Outcome {
	if content == nil {
		return NewOutcome(false, "no evidence cannot be judged by this rule")
	}
	return NewOutcome(false, fmt.Sprintf("%s evidence cannot be judged by this rule", content.Subtype()))
}
