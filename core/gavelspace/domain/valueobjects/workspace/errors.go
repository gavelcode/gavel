package workspace

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidBazelConfig = failure.New("invalid bazel config name", failure.Validation)
)
