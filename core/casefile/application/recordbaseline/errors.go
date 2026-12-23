package recordbaseline

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidCommand = failure.New("invalid record baseline command", failure.Validation)
	ErrNotJudged      = failure.New("case file is not judged yet", failure.Conflict)
)
