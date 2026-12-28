package activate

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid activate tenant command", failure.Validation)
