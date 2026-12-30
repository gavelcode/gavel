package verdict

import (
	"fmt"
	"time"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
)

type Result struct {
	outcome     Outcome
	rulings     []Ruling
	evaluatedAt time.Time
}

func Compose(rulings []Ruling, evaluatedAt time.Time) (Result, error) {
	if evaluatedAt.IsZero() {
		return Result{}, fmt.Errorf("%w: evaluatedAt must not be zero", ErrInvalidVerdict)
	}
	copied := make([]Ruling, len(rulings))
	copy(copied, rulings)

	return Result{
		outcome:     determineOutcome(copied),
		rulings:     copied,
		evaluatedAt: evaluatedAt,
	}, nil
}

func determineOutcome(rulings []Ruling) Outcome {
	for _, r := range rulings {
		if r.Evaluated() && !r.Passed() {
			return OutcomeFail
		}
	}
	return OutcomePass
}

func ReconstituteResult(outcomeStr string, rulings []Ruling, evaluatedAt time.Time) (Result, error) {
	outcome, err := NewOutcome(outcomeStr)
	if err != nil {
		return Result{}, fmt.Errorf("reconstitute verdict: %w", err)
	}
	if evaluatedAt.IsZero() {
		return Result{}, fmt.Errorf("%w: evaluatedAt must not be zero", ErrInvalidVerdict)
	}
	copied := make([]Ruling, len(rulings))
	copy(copied, rulings)
	return Result{
		outcome:     outcome,
		rulings:     copied,
		evaluatedAt: evaluatedAt,
	}, nil
}

func (v Result) Outcome() Outcome { return v.outcome }

func (v Result) Rulings() []Ruling {
	copied := make([]Ruling, len(v.rulings))
	copy(copied, v.rulings)
	return copied
}

func (v Result) EvaluatedAt() time.Time { return v.evaluatedAt }

func (v Result) AcceptsWhatWasSeen() bool {
	if !v.outcome.Approves() {
		return false
	}
	for _, ruling := range v.rulings {
		if !ruling.Evaluated() {
			return false
		}
	}
	return true
}

func (v Result) AcceptsFindings() bool {
	return v.AcceptsWhatWasSeen() && v.passedARuleOf(func(subtype evidence.Subtype) bool { return subtype.IsFindingBased() })
}

func (v Result) AcceptsViolations() bool {
	return v.AcceptsWhatWasSeen() && v.passedARuleOf(func(subtype evidence.Subtype) bool { return subtype.Equal(evidence.SubtypeArchitecture) })
}

func (v Result) passedARuleOf(kind func(evidence.Subtype) bool) bool {
	for _, ruling := range v.rulings {
		if kind(ruling.Subtype()) && ruling.Evaluated() && ruling.Passed() {
			return true
		}
	}
	return false
}

func (v Result) AnalysisCompleted() bool {
	for _, ruling := range v.rulings {
		if ruling.Subtype() == evidence.SubtypeToolExecution && !ruling.State().Equal(StatePassed) {
			return false
		}
	}
	return true
}
