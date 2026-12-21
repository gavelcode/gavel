package gavelconfig

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrReadConfig  = failure.New("read gavel config", failure.Validation)
	ErrParseConfig = failure.New("parse gavel config", failure.Validation)
)
