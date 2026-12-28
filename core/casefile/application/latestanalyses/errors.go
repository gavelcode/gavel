package latestanalyses

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid latest analyses query", failure.Validation)
