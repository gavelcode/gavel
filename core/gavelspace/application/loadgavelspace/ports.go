package loadgavelspace

import (
	"context"

	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects/archpolicy"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
)

type ArchPolicyLoader interface {
	LoadPolicy(workspace string) (archpolicy.Policy, error)
}

type ProjectSaver interface {
	Save(ctx context.Context, project aggregates.Project) error
}
