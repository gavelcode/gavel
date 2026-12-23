package workspace

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidBazelConfig = failure.New("bazel_config", failure.Validation)
	ErrInvalidWorkspace   = failure.New("invalid workspace", failure.Validation)
)
