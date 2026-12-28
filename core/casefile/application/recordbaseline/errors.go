package recordbaseline

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid record baseline command", failure.Validation)
)
