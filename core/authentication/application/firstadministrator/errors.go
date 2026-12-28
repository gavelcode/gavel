package firstadministrator

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid first administrator command", failure.Validation)
