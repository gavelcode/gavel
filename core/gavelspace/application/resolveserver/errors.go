package resolveserver

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrUnreadableDeclaration = failure.New("gavel.yaml cannot be read", failure.Validation)
