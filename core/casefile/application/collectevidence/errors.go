package collectevidence

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid collectevidence command", failure.Validation)
