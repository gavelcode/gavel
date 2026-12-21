package qualitygate

import "github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"

type Strategy interface {
	Evaluate(content evidence.Content) Outcome

	Equal(other Strategy) bool
}
