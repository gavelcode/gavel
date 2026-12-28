package create

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid create gavelspace command", failure.Validation)
