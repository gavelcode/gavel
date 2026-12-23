package judge

import (
	"context"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	parsecov "github.com/usegavel/gavel/core/casefile/application/parsecoverage"
	parsefind "github.com/usegavel/gavel/core/casefile/application/parsefindings"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
)

type SourceContext interface {
	CommitSHA(ctx context.Context) (string, error)
	Branch(ctx context.Context) (string, error)
}

type TargetQuery interface {
	QueryTargetsOfKind(ctx context.Context, workspace, pattern string, kinds []string) ([]string, error)
}

type TargetResolver interface {
	FindOwnerTarget(ctx context.Context, workspace, file string) (string, error)
}

type StructureVerifier interface {
	VerifyStructure(workspace string) ([]string, error)
}

type WorkspaceResolver func() (string, error)

type RemoteServer interface {
	sendtoserver.Server
	preparebaseline.BaselineFetcher
}

type ServerConnector func(serverURL, token string) (RemoteServer, error)

type deps struct {
	findings         *parsefind.Handler
	coverage         *parsecov.Handler
	submitH          *submit.Handler
	collectEvH       *collectevidence.Handler
	loadWorkspace    *loadgavelspace.Handler
	baselines        preparebaseline.BaselineRepository
	resolveWorkspace WorkspaceResolver
	source           SourceContext
	validate         StructureVerifier
	log              *slog.Logger
	connect          ServerConnector
	sources          sendtoserver.SourceReader
	server           RemoteServer
	sendToServer     *sendtoserver.Handler
	targetQuery      TargetQuery
	targetResolver   TargetResolver
}
