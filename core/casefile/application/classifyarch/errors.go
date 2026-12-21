package classifyarch

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid classifyarch command", failure.Validation)
