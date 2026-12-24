package getfollowedbranches

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid followed branches query", failure.Validation)
