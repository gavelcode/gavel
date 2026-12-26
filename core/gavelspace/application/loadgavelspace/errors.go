package loadgavelspace

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidQuery       = failure.New("invalid loadgavelspace query", failure.Validation)
	ErrInvalidDeclaration = failure.New("parse gavel config", failure.Validation)
	ErrNoArchPolicy       = failure.New("no architecture policy", failure.NotFound)
)
