package valueobjects

import (
	"fmt"
	"strings"

	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type ProjectRef struct {
	id            valueobjects.ProjectID
	targetPattern string
}

func NewProjectRef(id valueobjects.ProjectID, targetPattern string) (ProjectRef, error) {
	if strings.TrimSpace(targetPattern) == "" {
		return ProjectRef{}, fmt.Errorf("%w: target pattern must not be empty", ErrInvalidGavelspace)
	}
	return ProjectRef{id: id, targetPattern: targetPattern}, nil
}

func (r ProjectRef) ID() valueobjects.ProjectID { return r.id }
func (r ProjectRef) TargetPattern() string      { return r.targetPattern }
