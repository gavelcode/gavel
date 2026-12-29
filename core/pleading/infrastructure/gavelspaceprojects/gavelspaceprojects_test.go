package gavelspaceprojects_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/pleading/infrastructure/gavelspaceprojects"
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

const (
	firstProject  = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1"
	secondProject = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa2"
)

func TestProjectIDsOfRefusesAnIdThatIsNotAUUID(t *testing.T) {
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{ids: []string{"p-1"}}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.Error(t, err)
	assert.Contains(t, err.Error(), `project id "p-1"`)
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { gavelspaceprojects.New(nil) })
}

func TestProjectIDsOfAsksTheGavelspaceContextForTheTenantAndName(t *testing.T) {
	finder := &fakeFinder{ids: []string{firstProject, secondProject}}
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(finder))

	ids, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.NoError(t, err)
	require.Len(t, ids, 2)
	assert.Equal(t, firstProject, ids[0].String())
	assert.Equal(t, secondProject, ids[1].String())
	assert.Equal(t, testTenant, finder.tenantID)
	assert.Equal(t, "gavel", finder.name)
}

func TestProjectIDsOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{err: boom}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.ErrorIs(t, err, boom)
}

func TestProjectIDsOfThatStoresAnIdThatIsNotOneIsAFaultOfTheServer(t *testing.T) {
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{ids: []string{uuid.NewString(), "p-2"}}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, "gavel")

	require.Error(t, err)
	assert.Equal(t, failure.Internal, failure.Of(err))
}

func TestProjectIDsOfRejectsAnEmptyName(t *testing.T) {
	resolver := gavelspaceprojects.New(getprojectids.NewHandler(&fakeFinder{}))

	_, err := resolver.ProjectIDsOf(context.Background(), testTenant, " ")

	require.ErrorIs(t, err, getprojectids.ErrInvalidQuery)
}
