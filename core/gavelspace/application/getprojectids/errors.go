package getprojectids

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid gavelspace project ids query", failure.Validation)
