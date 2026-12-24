package workspace

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidBazelConfig = failure.New("invalid bazel config name", failure.Validation)
)
