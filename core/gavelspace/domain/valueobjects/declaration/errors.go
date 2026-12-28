package declaration

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidDeclaration = failure.New("invalid declaration", failure.Validation)
