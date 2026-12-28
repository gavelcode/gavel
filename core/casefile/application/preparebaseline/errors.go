package preparebaseline

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid preparebaseline command", failure.Validation)

var ErrRemoteBaselineNotFound = failure.New("the server has no baseline for the project", failure.NotFound)

var ErrRemoteProjectNotFound = failure.New("the server does not know the project", failure.NotFound)
