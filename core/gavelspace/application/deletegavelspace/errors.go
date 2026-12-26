package deletegavelspace

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid delete gavelspace command", failure.Validation)
