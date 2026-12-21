package listmytokens

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid list my tokens query", failure.Validation)
