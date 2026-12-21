package preparebaseline

import (
	"context"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type BaselineFetcher interface {
	FetchBaseline(ctx context.Context, projectKey, branch string) (*RemoteBaseline, error)
}

type RemoteBaseline struct {
	Fingerprints     []string
	ArchViolationIDs []string
	HasPrevious      bool
}

type FingerprintSeeder interface {
	PreloadFingerprints(projectID valueobjects.ProjectID, branch string, fingerprints []finding.FingerprintID)
}

type ProjectRepository = repositories.ProjectRepository
