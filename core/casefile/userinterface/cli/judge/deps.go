package judge

import (
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/declaredworkspace"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
	"github.com/usegavel/gavel/core/casefile/application/storedverdicts"
	"github.com/usegavel/gavel/core/casefile/application/submit"
)

type WorkspaceResolver func() (string, error)

type deps struct {
	submitH          *submit.Handler
	collectEvH       *collectevidence.Handler
	registrar        declaredworkspace.Registrar
	baselines        preparebaseline.BaselineRepository
	resolveWorkspace WorkspaceResolver
	source           judgeworkspace.SourceContext
	validate         judgeworkspace.StructureVerifier
	log              *slog.Logger
	connect          judgeworkspace.ServerConnector
	sources          sendtoserver.SourceReader
	projectGates     preparegate.ProjectGates
	verdicts         storedverdicts.Verdicts
	server           judgeworkspace.RemoteServer
	sendToServer     *sendtoserver.Handler
	targetResolver   judgeworkspace.TargetResolver
	files            judgeworkspace.WorkspaceFiles
}

func (d deps) targetFiles() judgeworkspace.TargetFiles {
	return judgeworkspace.TargetFiles{Files: d.files, Resolver: d.targetResolver, Log: d.log}
}
