package verdict

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidVerdict = failure.New("invalid verdict", failure.Validation)
