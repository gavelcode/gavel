package deletegavelspace

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid delete gavelspace command", failure.Validation)
