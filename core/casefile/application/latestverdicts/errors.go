package latestverdicts

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid latest verdicts query", failure.Validation)
