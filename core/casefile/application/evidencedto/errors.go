package evidencedto

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrIncompatibleEvidence = failure.New("incompatible evidence dto", failure.Validation)
