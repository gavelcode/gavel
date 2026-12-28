package getfollowedbranches

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid followed branches query", failure.Validation)
