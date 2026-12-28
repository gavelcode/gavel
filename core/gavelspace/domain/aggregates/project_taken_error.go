package aggregates

import (
	"fmt"

	gavelspacevo "github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectTakenError struct {
	project    projectvo.ProjectID
	gavelspace gavelspacevo.GavelspaceID
	label      string
}

func NewProjectTakenError(project projectvo.ProjectID, gavelspace gavelspacevo.GavelspaceID) *ProjectTakenError {
	return &ProjectTakenError{project: project, gavelspace: gavelspace}
}

func (e *ProjectTakenError) Project() projectvo.ProjectID { return e.project }

func (e *ProjectTakenError) Gavelspace() gavelspacevo.GavelspaceID { return e.gavelspace }

func (e *ProjectTakenError) Called(label string) *ProjectTakenError {
	return &ProjectTakenError{project: e.project, gavelspace: e.gavelspace, label: label}
}

func (e *ProjectTakenError) Error() string {
	name := e.label
	if name == "" {
		name = e.project.String()
	}
	return fmt.Sprintf("the project %s belongs to the gavelspace %s: take it out of there first, or rename this one in gavel.yaml", name, e.gavelspace)
}

func (e *ProjectTakenError) Kind() failure.Kind { return failure.Conflict }

func (e *ProjectTakenError) Is(target error) bool { return target == ErrProjectInAnotherGavelspace }
