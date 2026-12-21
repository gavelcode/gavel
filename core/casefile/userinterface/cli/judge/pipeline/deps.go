package pipeline

import (
	"log/slog"

	ingestcov "github.com/usegavel/gavel/core/casefile/application/ingestcoverage"
	ingestfind "github.com/usegavel/gavel/core/casefile/application/ingestfindings"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	apiclient "github.com/usegavel/gavel/core/platform/userinterface/api/client"
)

type Deps struct {
	Log          *slog.Logger
	Submit       *submit.Handler
	Findings     *ingestfind.Handler
	Coverage     *ingestcov.Handler
	ServerClient *apiclient.Client
}
