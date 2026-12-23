package getprojectids

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid gavelspace project ids query", failure.Validation)
