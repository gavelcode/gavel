package adoptinitialgate

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid adopt initial gate command", failure.Validation)
