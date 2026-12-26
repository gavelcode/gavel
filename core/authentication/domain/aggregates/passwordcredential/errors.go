package passwordcredential

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrNotFound         = failure.New("password credential not found", failure.NotFound)
	ErrConcurrentUpdate = failure.New("password credential was changed by someone else", failure.Conflict)
)
