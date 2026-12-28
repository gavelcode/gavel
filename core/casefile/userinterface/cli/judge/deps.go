package judge

import (
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
)

type WorkspaceResolver func() (string, error)

type Runner struct {
	handler          *judgeworkspace.Handler
	resolveWorkspace WorkspaceResolver
	log              *slog.Logger
}
