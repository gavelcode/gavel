package evidencedto

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrIncompatibleEvidence = failure.New("incompatible evidence dto", failure.Validation)
