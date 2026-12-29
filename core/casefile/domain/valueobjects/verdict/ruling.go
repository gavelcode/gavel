package verdict

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"

type Ruling struct {
	subtype    evidence.Subtype
	passed     bool
	detail     string
	conditions []Condition

	notEvaluated bool
	incomplete   bool
}

func NewRuling(subtype evidence.Subtype, passed bool, detail string, conditions ...Condition) Ruling {
	copied := make([]Condition, len(conditions))
	copy(copied, conditions)
	return Ruling{
		subtype:    subtype,
		passed:     passed,
		detail:     detail,
		conditions: copied,
	}
}

func NotEvaluated(subtype evidence.Subtype) Ruling {
	return Ruling{subtype: subtype, passed: true, notEvaluated: true}
}

func Incomplete(subtype evidence.Subtype, detail string) Ruling {
	return Ruling{subtype: subtype, passed: true, detail: detail, incomplete: true}
}

func (r Ruling) LeftIncomplete(detail string) Ruling {
	if !r.passed {
		return r
	}
	r.incomplete = true
	if r.detail == "" {
		r.detail = detail
	} else {
		r.detail = r.detail + "; " + detail
	}
	return r
}

func ReconstituteRuling(subtype evidence.Subtype, state State, detail string, conditions ...Condition) Ruling {
	ruling := NewRuling(subtype, !state.Equal(StateFailed), detail, conditions...)
	ruling.notEvaluated = state.Equal(StateNotEvaluated)
	ruling.incomplete = state.Equal(StateIncomplete)
	return ruling
}

func (r Ruling) State() State {
	switch {
	case r.notEvaluated:
		return StateNotEvaluated
	case !r.passed:
		return StateFailed
	case r.incomplete:
		return StateIncomplete
	}
	return StatePassed
}

func (r Ruling) Evaluated() bool { return !r.notEvaluated }

func (r Ruling) FailedForWhatIsNew() bool {
	if r.passed || !r.subtype.CountsWhatIsNew() {
		return false
	}
	for _, condition := range r.conditions {
		if !condition.Passed() && condition.Name() != ConditionResolved {
			return true
		}
	}
	return false
}

func (r Ruling) Subtype() evidence.Subtype { return r.subtype }
func (r Ruling) Passed() bool              { return r.passed }
func (r Ruling) Detail() string            { return r.detail }

func (r Ruling) Conditions() []Condition {
	copied := make([]Condition, len(r.conditions))
	copy(copied, r.conditions)
	return copied
}
