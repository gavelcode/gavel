package valueobjects

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCaseFile = failure.New("invalid case file", failure.Validation)

var ErrInvalidSourcePath = failure.New("invalid source path", failure.Validation)
