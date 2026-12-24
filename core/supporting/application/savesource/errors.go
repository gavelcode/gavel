package savesource

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid save source command", failure.Validation)
	ErrCommitRequired = failure.New("commit is required", failure.Validation)
)
