package gavelspaceprojects_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/gavelspaceprojects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/getprojectids"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeFinder struct {
	ids      []string
	err      error
	tenantID tenant.TenantID
	name     string
}

func (f *fakeFinder) ProjectIDsOf(_ context.Context, tenantID tenant.TenantID, name string) ([]string, error) {
	f.tenantID, f.name = tenantID, name
	return f.ids, f.err
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { gavelspaceprojects.New(nil) })
}

func TestProjectIDsOfAsksTheGavelspaceContextForTheTenantAndName(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{ids: []string{first, second}}
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(finder))

	ids, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.NoError(t, err)
	require.Len(t, ids, 2)
	assert.Equal(t, first, ids[0].String())
	assert.Equal(t, second, ids[1].String())
	assert.Equal(t, testTenant, finder.tenantID)
	assert.Equal(t, "gavel", finder.name)
}

func TestProjectIDsOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{err: boom}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.ErrorIs(t, err, boom)
}

func TestProjectIDsOfRefusesAProjectThatIsNotAnId(t *testing.T) {
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{ids: []string{uuid.NewString(), "p-2"}}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.Error(t, err)
	assert.Contains(t, err.Error(), `"p-2"`)
	assert.Equal(t, failure.Internal, failure.Of(err))
}

func TestProjectIDsOfRejectsAnEmptyName(t *testing.T) {
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, " ")

	require.ErrorIs(t, err, getprojectids.ErrInvalidQuery)
}
