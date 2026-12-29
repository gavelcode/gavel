package declare

import (
	"fmt"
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

type unreadableProjectError struct {
	key   string
	cause error
}

func (e unreadableProjectError) Error() string {
	return fmt.Sprintf("stored project %s cannot be read: %v", e.key, e.cause)
}

func (e unreadableProjectError) Kind() failure.Kind { return failure.Internal }

func (e unreadableProjectError) Unwrap() error { return e.cause }
