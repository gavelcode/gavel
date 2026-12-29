package declaredproject

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidDeclaration     = failure.New("invalid project declaration", failure.Validation)
	ErrDuplicateTargetPattern = failure.New("duplicate target pattern", failure.Conflict)
	ErrNameWithoutKey         = failure.New("needs at least one letter from a to z or a digit", failure.Validation)
)

type EmptyGateError struct{}

func (EmptyGateError) Error() string {
	return "quality_gate: has no rules: list the rules of the gate or remove quality_gate"
}

func (EmptyGateError) Kind() failure.Kind { return failure.Validation }
