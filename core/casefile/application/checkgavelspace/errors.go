package checkgavelspace

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidQuery               = failure.New("invalid gavelspace check query", failure.Validation)
	ErrProjectInAnotherGavelspace = failure.New("the project belongs to another gavelspace", failure.Conflict)
)

type projectTakenError struct {
	project string
	owner   string
}

func (e projectTakenError) Error() string {
	return "the project " + e.project + " of this organization belongs to the gavelspace " + e.owner +
		": rename it in gavel.yaml, or, if this repository was renamed, remove it from " + e.owner
}

func (e projectTakenError) Kind() failure.Kind { return failure.Conflict }

func (e projectTakenError) Unwrap() error { return ErrProjectInAnotherGavelspace }
