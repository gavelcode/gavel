package resolve

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid resolve pleading command", failure.Validation)
