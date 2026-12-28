package getbykey

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidQuery = failure.New("invalid project getbykey query", failure.Validation)
