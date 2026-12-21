package updatelanguages

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidCommand = failure.New("invalid update languages command", failure.Validation)
