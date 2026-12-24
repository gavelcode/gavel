package declaredproject

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrInvalidDeclaration = failure.New("invalid project declaration", failure.Validation)
