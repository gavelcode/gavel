package ownerofproject_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/gavelspace/ownerofproject"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	testTenant  = "22222222-2222-2222-2222-222222222222"
	testProject = "33333333-3333-3333-3333-333333333333"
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

func TestNewQueryRefusesWhatIsNotAnId(t *testing.T) {
	for name, ids := range map[string][2]string{
		"empty tenant":   {"", testProject},
		"bad tenant":     {"x", testProject},
		"empty project":  {testTenant, ""},
		"bad project":    {testTenant, "x"},
		"blank everyone": {" ", " "},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ownerofproject.NewQuery(ids[0], ids[1])
			require.ErrorIs(t, err, ownerofproject.ErrInvalidQuery)
		})
	}
}

func TestExecuteSaysWhichGavelspaceHasTheProject(t *testing.T) {
	finder := &fakeFinder{owner: "shop", found: true}
	query, err := ownerofproject.NewQuery(testTenant, testProject)
	require.NoError(t, err)

	result, err := ownerofproject.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.True(t, result.Owned)
	assert.Equal(t, "shop", result.Gavelspace)
	assert.Equal(t, testProject, finder.project.String())
	assert.Equal(t, uuid.MustParse(testTenant), finder.tenant.UUID())
}

func TestExecuteOfAProjectOfNoGavelspaceSaysSo(t *testing.T) {
	query, err := ownerofproject.NewQuery(testTenant, testProject)
	require.NoError(t, err)

	result, err := ownerofproject.NewHandler(&fakeFinder{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.False(t, result.Owned)
}

func TestExecuteSaysWhatItWasDoing(t *testing.T) {
	query, err := ownerofproject.NewQuery(testTenant, testProject)
	require.NoError(t, err)

	_, err = ownerofproject.NewHandler(&fakeFinder{err: errors.New("store down")}).Execute(context.Background(), query)

	require.ErrorContains(t, err, "gavelspace of project "+testProject)
	require.ErrorContains(t, err, "store down")
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { ownerofproject.NewHandler(nil) })
}
