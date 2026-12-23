package valueobjects

import (
	"fmt"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectRef struct {
	id            valueobjects.ProjectID
	targetPattern valueobjects.TargetPattern
}

func NewProjectRef(projectID valueobjects.ProjectID, targetPattern valueobjects.TargetPattern) (ProjectRef, error) {
	if projectID.IsZero() {
		return ProjectRef{}, fmt.Errorf("%w: project id must not be zero", ErrInvalidGavelspace)
	}
	if targetPattern.IsZero() {
		return ProjectRef{}, fmt.Errorf("%w: target pattern must not be empty", ErrInvalidGavelspace)
	}
	return ProjectRef{id: projectID, targetPattern: targetPattern}, nil
}

func (r ProjectRef) ID() valueobjects.ProjectID          { return r.id }
func (r ProjectRef) TargetPattern() string               { return r.targetPattern.String() }
func (r ProjectRef) Pattern() valueobjects.TargetPattern { return r.targetPattern }
