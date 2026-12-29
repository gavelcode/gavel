package memberview

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrUserNotFound   = failure.New("user not found", failure.NotFound)
	ErrTenantNotFound = failure.New("tenant not found", failure.NotFound)
)
