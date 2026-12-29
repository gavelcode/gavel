package finalize

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"

type RulingView struct {
	Subtype string
	Passed  bool
	Detail  string
	State   string

	FailedForWhatIsNew bool
}

func (view RulingView) WasNotEvaluated() bool {
	return view.State == verdict.StateNotEvaluated.String()
}

func (view RulingView) WasIncomplete() bool {
	return view.State == verdict.StateIncomplete.String()
}
