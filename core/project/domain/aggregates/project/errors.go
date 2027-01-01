package project

import (
	"fmt"

	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var ErrDuplicateProjectKey = failure.New("duplicate project key", failure.Conflict)

var ErrConcurrentUpdate = failure.New("project was changed concurrently", failure.Conflict)

var ErrPartChangedMeanwhile = failure.New("the project was changed by another request; try again", failure.Conflict)

var ErrGateAlreadySet = failure.New("the quality gate of the project was already decided", failure.Conflict)

var ErrProjectNotFound = failure.New("project not found", failure.NotFound)

var errNoMoment = fmt.Errorf("%w: occurredAt must not be zero", valueobjects.ErrInvalidProject)
