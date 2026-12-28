package gavelconfig

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrReadConfig = failure.New("read gavel config", failure.Validation)
