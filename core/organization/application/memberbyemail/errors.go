package memberbyemail

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid member by email query", failure.Validation)
