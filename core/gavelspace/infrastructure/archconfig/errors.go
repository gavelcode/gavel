package archconfig

import "github.com/usegavel/gavel/core/shared/domain/failure"

var (
	ErrReadConfig  = failure.New("read architecture config", failure.Validation)
	ErrParseConfig = failure.New("parse architecture config", failure.Validation)
	ErrWriteConfig = failure.New("write architecture config", failure.Internal)
)
