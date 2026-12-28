package changemember

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid change member command", failure.Validation)
