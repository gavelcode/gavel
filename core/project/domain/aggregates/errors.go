package aggregates

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrDuplicateProjectKey = failure.New("duplicate project key", failure.Conflict)

var ErrConcurrentUpdate = failure.New("project was changed concurrently", failure.Conflict)

var ErrGateAlreadySet = failure.New("the quality gate of the project was already decided", failure.Conflict)

var ErrProjectNotFound = failure.New("project not found", failure.NotFound)
