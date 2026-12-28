package listmytokens

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid list my tokens query", failure.Validation)
