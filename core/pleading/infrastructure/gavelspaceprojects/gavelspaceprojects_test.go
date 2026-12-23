package gavelspaceprojects_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/getprojectids"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/pleading/infrastructure/gavelspaceprojects"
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
	finder := &fakeFinder{ids: []string{"p-1", "p-2"}}
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(finder))

	ids, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.NoError(t, err)
	assert.Equal(t, []string{"p-1", "p-2"}, ids)
	assert.Equal(t, testTenant, finder.tenantID)
	assert.Equal(t, "gavel", finder.name)
}

func TestProjectIDsOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{err: boom}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.ErrorIs(t, err, boom)
}

func TestProjectIDsOfRejectsAnEmptyName(t *testing.T) {
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, " ")

	require.ErrorIs(t, err, getprojectids.ErrInvalidQuery)
}
