package latestverdicts

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid latest verdicts query", failure.Validation)
