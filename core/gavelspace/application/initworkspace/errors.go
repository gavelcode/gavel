package initworkspace

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand       = failure.New("invalid initworkspace command", failure.Validation)
	ErrRefusedProject       = failure.New("project refused", failure.Validation)
	ErrUnreadableSource     = failure.New("source declaration cannot be used", failure.Validation)
	ErrUnusableArchitecture = failure.New("architecture file cannot be used", failure.Validation)
	ErrMissingArchitecture  = failure.New("architecture file is missing", failure.Validation)
	ErrWriteDeclaration     = failure.New("write declaration", failure.Internal)
	ErrInstallBazelFiles    = failure.New("install bazel files", failure.Internal)
)
