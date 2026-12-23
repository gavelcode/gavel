package pipeline

import (
	"log/slog"

	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	apiclient "github.com/usegavel/gavel/core/platform/userinterface/api/client"
)

type Deps struct {
	Log          *slog.Logger
	Submit       *submit.Handler
	Findings     *parsefind.Handler
	Coverage     *parsecov.Handler
	ServerClient *apiclient.Client
}
