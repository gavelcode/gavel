package initworkspace

import "github.com/usegavel/gavel/core/platform/domain/failure"

var (
	ErrInvalidCommand       = failure.New("invalid initworkspace command", failure.Validation)
	ErrRefusedProject       = failure.New("project refused", failure.Validation)
	ErrUnreadableSource     = failure.New("source declaration cannot be used", failure.Validation)
	ErrUnusableArchitecture = failure.New("architecture file cannot be used", failure.Validation)
	ErrMissingArchitecture  = failure.New("architecture file is missing", failure.Validation)
	ErrDeclarationKept      = failure.New("workspace is already declared", failure.Validation)
	ErrWrongPlace           = failure.New("config is not where this workspace keeps its declaration", failure.Validation)
	ErrNotADeclaration      = failure.New("target is not a declaration of Gavel", failure.Validation)
	ErrOutsideWorkspace     = failure.New("target is outside the workspace", failure.Validation)
	ErrWriteDeclaration     = failure.New("write declaration", failure.Internal)
	ErrInstallBazelFiles    = failure.New("install bazel files", failure.Internal)
)
