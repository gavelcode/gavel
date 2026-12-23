package sendtoserver

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid sendtoserver command", failure.Validation)
