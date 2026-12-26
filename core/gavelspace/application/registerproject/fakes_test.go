package registerproject_test

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

type fakeGavelspaceRepo struct {
	gavelspaces map[string]aggregates.Gavelspace
	saveErr     error
}

func newFakeGavelspaceRepo() *fakeGavelspaceRepo {
	return &fakeGavelspaceRepo{gavelspaces: map[string]aggregates.Gavelspace{}}
}

func (r *fakeGavelspaceRepo) seed(gs aggregates.Gavelspace) {
	r.gavelspaces[gs.ID().String()] = gs
}

func (r *fakeGavelspaceRepo) FindByName(_ context.Context, _ tenant.TenantID, name valueobjects.GavelspaceID) (aggregates.Gavelspace, error) {
	gs, ok := r.gavelspaces[name.String()]
	if !ok {
		return aggregates.Gavelspace{}, fmt.Errorf("gavelspace not found: %s", name)
	}
	return gs, nil
}

func (r *fakeGavelspaceRepo) Save(_ context.Context, gs aggregates.Gavelspace) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	r.gavelspaces[gs.ID().String()] = gs
	return nil
}

const testTenant = "22222222-2222-2222-2222-222222222222"

var testTenantID = tenant.NewTenantID(uuid.MustParse(testTenant))
