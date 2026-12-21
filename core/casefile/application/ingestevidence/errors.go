package ingestevidence

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid ingest evidence command", failure.Validation)
