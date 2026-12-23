package evidence

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrInvalidSubtype    = failure.New("invalid evidence subtype", failure.Validation)
	ErrInvalidEvidence   = failure.New("invalid evidence", failure.Validation)
	ErrInvalidProvenance = failure.New("invalid evidence provenance", failure.Validation)
)
