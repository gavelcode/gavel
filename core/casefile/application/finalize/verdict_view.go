package finalize

import (
	"time"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
)

type VerdictView struct {
	Outcome     string
	Rulings     []RulingView
	EvaluatedAt time.Time
}

func Approves(outcome string) bool {
	known, err := verdict.NewOutcome(outcome)
	return err == nil && known.Approves()
}
