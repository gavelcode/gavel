package declare

import (
	"strings"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
)

var (
	ErrProjectInAnotherGavelspace = gavelspaceagg.ErrProjectInAnotherGavelspace
	ErrInvalidCommand             = failure.New("invalid declare gavelspace command", failure.Validation)
	ErrUnknownProject             = failure.New("the project does not exist in this organization", failure.NotFound)
)

type unknownProjectsError struct {
	keys []string
}

func (e unknownProjectsError) Error() string {
	return "these projects do not exist in this organization: " + strings.Join(e.keys, ", ")
}

func (e unknownProjectsError) Kind() failure.Kind { return failure.NotFound }

func (e unknownProjectsError) Unwrap() error { return ErrUnknownProject }
