package apitoken

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalid  = failure.New("invalid api token", failure.Validation)
	ErrNotFound = failure.New("api token not found", failure.NotFound)
)
