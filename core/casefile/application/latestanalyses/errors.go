package latestanalyses

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidQuery = failure.New("invalid latest analyses query", failure.Validation)
