package qualitygate

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"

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
