package memberbyslug

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid member by slug query", failure.Validation)
