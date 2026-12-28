package getsummaries

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid project summaries query", failure.Validation)
