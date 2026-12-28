package archpolicy

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidLayer    = failure.New("invalid layer", failure.Validation)
	ErrInvalidDenyRule = failure.New("invalid deny rule", failure.Validation)
	ErrInvalidPolicy   = failure.New("invalid architecture policy", failure.Validation)

	ErrLayerWithoutFolder = failure.New("layers that match no folder of the repository", failure.Validation)
)
