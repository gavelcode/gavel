package resolveserver

import "github.com/usegavel/gavel/core/shared/domain/failure"

var ErrUnreadableDeclaration = failure.New("gavel.yaml cannot be read", failure.Validation)
