package registerproject

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/domain/aggregates"
	"github.com/usegavel/gavel/core/gavelspace/domain/valueobjects"
	"github.com/usegavel/gavel/core/gavelspace/gavelspacetest"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

type stubRepo struct {
	gs      aggregates.Gavelspace
	findErr error
}

func (s *stubRepo) FindByName(_ context.Context, _ tenant.TenantID, _ valueobjects.GavelspaceID) (aggregates.Gavelspace, error) {
	if s.findErr != nil {
		return aggregates.Gavelspace{}, s.findErr
	}
	return s.gs, nil
}

func (s *stubRepo) Save(_ context.Context, _ aggregates.Gavelspace) error { return nil }

func TestExecuteInvalidTargetPatternFromDomain(t *testing.T) {
	gs, err := aggregates.NewGavelspace(tenant.NewTenantID(uuid.MustParse(testTenant)), gavelspacetest.ID(t, "alpha"))
	require.NoError(t, err)

	handler := &Handler{gavelspaces: &stubRepo{gs: gs}}

	cmd := Command{
		tenantID:       tenant.NewTenantID(uuid.MustParse(testTenant)),
		gavelspaceName: gavelspacetest.ID(t, "alpha"),
		projectID:      projectvo.NewProjectID(uuid.New()),
		targetPattern:  "   ",
	}

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "new project ref")
}

const testTenant = "22222222-2222-2222-2222-222222222222"
