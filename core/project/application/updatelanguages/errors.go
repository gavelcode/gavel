package updatelanguages

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid update languages command", failure.Validation)
