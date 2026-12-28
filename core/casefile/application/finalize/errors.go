package finalize

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid finalize command", failure.Validation)
	ErrUnknownTests   = failure.New("tests must be one of passed, failed, incomplete, not_run", failure.Validation)
)
