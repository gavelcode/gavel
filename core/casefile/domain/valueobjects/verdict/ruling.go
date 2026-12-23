package verdict

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"

type Ruling struct {
	subtype    evidence.Subtype
	passed     bool
	detail     string
	conditions []Condition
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

func (r Ruling) Subtype() evidence.Subtype { return r.subtype }
func (r Ruling) Passed() bool              { return r.passed }
func (r Ruling) Detail() string            { return r.detail }

func (r Ruling) Conditions() []Condition {
	copied := make([]Condition, len(r.conditions))
	copy(copied, r.conditions)
	return copied
}
