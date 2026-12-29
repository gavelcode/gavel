package gavelspaceowner_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceowner"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/ownerofproject"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTenant  = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
	testProject = projectvo.NewProjectID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
)

type fakeFinder struct {
	owner   string
	found   bool
	err     error
	tenant  tenant.TenantID
	project projectvo.ProjectID
}

func (f *fakeFinder) OwnerOf(_ context.Context, tenantID tenant.TenantID, projectID projectvo.ProjectID) (string, bool, error) {
	f.tenant, f.project = tenantID, projectID
	return f.owner, f.found, f.err
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { gavelspaceowner.New(nil) })
}

func TestOwnerOfAsksTheGavelspaceContextForTheTenantAndProject(t *testing.T) {
	finder := &fakeFinder{owner: "shop", found: true}

	owner, owned, err := gavelspaceowner.New(ownerofproject.NewHandler(finder)).OwnerOf(context.Background(), testTenant, testProject)

	require.NoError(t, err)
	assert.True(t, owned)
	assert.Equal(t, "shop", owner)
	assert.Equal(t, testTenant, finder.tenant)
	assert.Equal(t, testProject, finder.project)
}

func TestOwnerOfAProjectOfNoGavelspaceIsNotOwned(t *testing.T) {
	_, owned, err := gavelspaceowner.New(ownerofproject.NewHandler(&fakeFinder{})).OwnerOf(context.Background(), testTenant, testProject)

	require.NoError(t, err)
	assert.False(t, owned)
}

func TestOwnerOfSaysWhatItWasDoingWhenTheStoreFails(t *testing.T) {
	_, _, err := gavelspaceowner.New(ownerofproject.NewHandler(&fakeFinder{err: errors.New("store down")})).OwnerOf(context.Background(), testTenant, testProject)

	require.ErrorContains(t, err, "gavelspace of the project")
	require.ErrorContains(t, err, "store down")
}
