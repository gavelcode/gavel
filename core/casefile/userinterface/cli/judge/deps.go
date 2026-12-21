package judge

import (
	"context"
	"log/slog"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	ingestcov "github.com/usegavel/gavel/core/casefile/application/ingestcoverage"
	ingestfind "github.com/usegavel/gavel/core/casefile/application/ingestfindings"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/gavelspace/application/loadgavelspace"
	apiclient "github.com/usegavel/gavel/core/platform/userinterface/api/client"
	"github.com/usegavel/gavel/core/project/application/preparebaseline"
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

type deps struct {
	findings         *ingestfind.Handler
	coverage         *ingestcov.Handler
	submitH          *submit.Handler
	collectEvH       *collectevidence.Handler
	loadWorkspace    *loadgavelspace.Handler
	projectRepo      preparebaseline.ProjectRepository
	fpSeeder         preparebaseline.FingerprintSeeder
	resolveWorkspace WorkspaceResolver
	source           SourceContext
	validate         StructureVerifier
	log              *slog.Logger
	serverClient     *apiclient.Client
	targetQuery      TargetQuery
	targetResolver   TargetResolver
}
