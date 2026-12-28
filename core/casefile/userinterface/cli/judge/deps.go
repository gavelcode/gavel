package judge

import (
	"context"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
)

type SourceContext interface {
	CommitSHA(ctx context.Context) (string, error)
	Branch(ctx context.Context) (string, error)
}

type TargetResolver interface {
	FindOwnerTarget(ctx context.Context, workspace, file string) (string, error)
}

type StructureVerifier interface {
	VerifyStructure(workspace string) ([]string, error)
}

type WorkspaceResolver func() (string, error)

type GavelspaceDeclarer interface {
	DeclareGavelspace(ctx context.Context, gavelspace string, projectKeys []string) error
}

type RemoteServer interface {
	sendtoserver.Server
	preparebaseline.BaselineFetcher
	preparegate.GateSource
	GavelspaceDeclarer
}

type ServerConnector func(serverURL, token, gavelspace string) (RemoteServer, error)

type deps struct {
	submitH          *submit.Handler
	collectEvH       *collectevidence.Handler
	registrar        declaredworkspace.Registrar
	baselines        preparebaseline.BaselineRepository
	resolveWorkspace WorkspaceResolver
	source           SourceContext
	validate         StructureVerifier
	log              *slog.Logger
	connect          ServerConnector
	sources          sendtoserver.SourceReader
	projectGates     preparegate.ProjectGates
	verdicts         storedverdicts.Verdicts
	server           RemoteServer
	sendToServer     *sendtoserver.Handler
	targetResolver   TargetResolver
}
