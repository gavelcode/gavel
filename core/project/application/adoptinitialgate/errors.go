package adoptinitialgate

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid adopt initial gate command", failure.Validation)
