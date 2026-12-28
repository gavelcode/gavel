package preparegate

import "github.com/usegavel/gavel/core/platform/domain/failure"

var ErrInvalidCommand = failure.New("invalid preparegate command", failure.Validation)

var ErrProjectNotOnServer = failure.New("the server does not know the project", failure.NotFound)

var ErrUnknownRule = failure.New("the quality gate on the server has a rule this gavel does not know", failure.Validation)

var ErrGateNotPublished = failure.New("the server does not publish its quality gate in full", failure.Validation)
