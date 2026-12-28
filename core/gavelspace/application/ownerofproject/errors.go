package ownerofproject

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid gavelspace of project query", failure.Validation)
