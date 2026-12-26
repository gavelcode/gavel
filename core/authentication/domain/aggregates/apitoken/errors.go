package apitoken

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrNotFound         = failure.New("api token not found", failure.NotFound)
	ErrConcurrentUpdate = failure.New("api token was changed by someone else", failure.Conflict)
)
