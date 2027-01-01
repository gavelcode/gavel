package get

import "github.com/usegavel/gavel/core/casefile/application/latestverdicts"

type RulingView struct {
	Subtype    string
	Passed     bool
	Detail     string
	State      string
	Conditions []latestverdicts.Condition
}
