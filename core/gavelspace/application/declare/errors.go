package declare

import (
	"strings"

	"github.com/usegavel/gavel/core/shared/domain/failure"
)

var (
	ErrInvalidCommand = failure.New("invalid declare gavelspace command", failure.Validation)
	ErrUnknownProject = failure.New("the project does not exist in this organization", failure.NotFound)
)

type unknownProjects struct {
	keys []string
}

func (e unknownProjects) Error() string {
	return "these projects do not exist in this organization: " + strings.Join(e.keys, ", ")
}

func (e unknownProjects) Kind() failure.Kind { return failure.NotFound }

func (e unknownProjects) Unwrap() error { return ErrUnknownProject }
