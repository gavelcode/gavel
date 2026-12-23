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

func Declare(outcome Outcome, rulings []Ruling, evaluatedAt time.Time) (Result, error) {
	composed, err := Compose(rulings, evaluatedAt)
	if err != nil {
		return Result{}, err
	}
	if !composed.outcome.Equal(outcome) {
		return Result{}, fmt.Errorf("%w: declared %s but the rulings amount to %s", ErrInvalidVerdict, outcome, composed.outcome)
	}
	return composed, nil
}

func determineOutcome(rulings []Ruling) Outcome {
	for _, r := range rulings {
		if !r.Passed() {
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

func (v Result) AnalysisCompleted() bool {
	for _, ruling := range v.rulings {
		if ruling.Subtype() == evidence.SubtypeToolExecution && !ruling.Passed() {
			return false
		}
	}
	return true
}
