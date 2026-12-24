package getsource

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidQuery          = failure.New("invalid get source query", failure.Validation)
	ErrCommitAndPathRequired = failure.New("commit and path are required", failure.Validation)
)
