package verdict

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidVerdict = failure.New("invalid verdict", failure.Validation)
