package projecttest

import (
	"context"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/latestanalysis"
)

type NoAnalyses struct{}

func (NoAnalyses) OfProjects(context.Context, tenant.TenantID, []latestanalysis.Followed) (map[string]latestanalysis.Analysis, error) {
	return map[string]latestanalysis.Analysis{}, nil
}
