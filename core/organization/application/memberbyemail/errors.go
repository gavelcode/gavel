package memberbyemail

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid member by email query", failure.Validation)
