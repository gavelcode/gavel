package session

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrNotFound = failure.New("session not found", failure.NotFound)
)
