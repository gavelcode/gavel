package gavelspaceowner

import (
	"context"
	"fmt"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/ownerofproject"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var _ checkgavelspace.Owners = (*Resolver)(nil)

type Resolver struct {
	owners *ownerofproject.Handler
}

func New(owners *ownerofproject.Handler) *Resolver {
	if owners == nil {
		panic("gavelspaceowner: ownerofproject handler must not be nil")
	}
	return &Resolver{owners: owners}
}

func (r *Resolver) OwnerOf(ctx context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (string, bool, error) {
	query, err := ownerofproject.NewQuery(tenantID.String(), projectID.String())
	if err != nil {
		return "", false, fmt.Errorf("gavelspace of the project query: %w", err)
	}
	result, err := r.owners.Execute(ctx, query)
	if err != nil {
		return "", false, fmt.Errorf("gavelspace of the project: %w", err)
	}
	return result.Gavelspace, result.Owned, nil
}
