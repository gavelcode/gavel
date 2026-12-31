package judgeworkspace

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/application/preparegate"
	"github.com/usegavel/gavel/core/casefile/application/sendtoserver"
)

type SourceContext interface {
	CommitSHA(ctx context.Context, workspace string) (string, error)
	Branch(ctx context.Context, workspace string) (string, error)
	Changes(ctx context.Context, workspace string) (tracked, untracked []string, err error)
}

type TargetResolver interface {
	FindOwnerTarget(ctx context.Context, workspace, file string) (string, error)
	ReadsFile(ctx context.Context, workspace, ownerTarget, file string, selection map[string][]string, bridged bool) (bool, error)
	FilesListedBy(ctx context.Context, workspace string, labels []string, files []string) (map[string]bool, error)
}

type StructureVerifier interface {
	VerifyStructure(workspace string) ([]string, error)
	VerifyTooling(workspace string, selection map[string][]string) ([]string, error)
}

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
