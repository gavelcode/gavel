package judgeworkspace

import (
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/submit"
)

type runDeps struct {
	Log     *slog.Logger
	Notices Notices
	Submit  *submit.Handler
	Server  *sendtoserver.Handler
}
