package model

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidProject = failure.New("invalid project", failure.Validation)

var ErrInvalidBridge = failure.New("invalid bridge", failure.Validation)

var ErrDuplicateProjectKey = failure.New("duplicate project key", failure.Conflict)
