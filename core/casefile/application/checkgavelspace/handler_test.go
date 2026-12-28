package checkgavelspace_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/checkgavelspace"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	testTenant  = "22222222-2222-2222-2222-222222222222"
	testProject = "33333333-3333-3333-3333-333333333333"
)

type fakeOwners struct {
	owner string
	found bool
	err   error
}

func (f fakeOwners) OwnerOf(context.Context, tenant.TenantID, projectvo.ProjectID) (string, bool, error) {
	return f.owner, f.found, f.err
}

type fakeKeys struct {
	keys map[string]string
	err  error
}

func (f fakeKeys) KeysOf(context.Context, tenant.TenantID, []projectvo.ProjectID) (map[string]string, error) {
	return f.keys, f.err
}

func query(t *testing.T, gavelspace string) checkgavelspace.Query {
	t.Helper()
	built, err := checkgavelspace.NewQuery(testTenant, testProject, gavelspace)
	require.NoError(t, err)
	return built
}

func handlerOf(owners fakeOwners) *checkgavelspace.Handler {
	return checkgavelspace.NewHandler(owners, fakeKeys{keys: map[string]string{testProject: "backend"}})
}

func TestNewQueryRefusesWhatIsNotAnId(t *testing.T) {
	for name, ids := range map[string][3]string{
		"empty tenant":     {"", testProject, "shop"},
		"bad tenant":       {"x", testProject, "shop"},
		"empty project":    {testTenant, "", "shop"},
		"bad project":      {testTenant, "x", "shop"},
		"blank gavelspace": {testTenant, testProject, "  "},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := checkgavelspace.NewQuery(ids[0], ids[1], ids[2])
			require.ErrorIs(t, err, checkgavelspace.ErrInvalidQuery)
		})
	}
}

func TestAProjectOfNoGavelspaceIsAccepted(t *testing.T) {
	require.NoError(t, handlerOf(fakeOwners{}).Execute(context.Background(), query(t, "shop")))
}

func TestAProjectOfTheGavelspaceTheRunNamesIsAccepted(t *testing.T) {
	require.NoError(t, handlerOf(fakeOwners{owner: "shop", found: true}).Execute(context.Background(), query(t, " shop ")))
}

func TestAProjectOfAnotherGavelspaceIsRefusedSayingWhatToDo(t *testing.T) {
	err := handlerOf(fakeOwners{owner: "shop", found: true}).Execute(context.Background(), query(t, "store"))

	require.ErrorIs(t, err, checkgavelspace.ErrProjectInAnotherGavelspace)
	assert.Equal(t, failure.Conflict, failure.Of(err))
	assert.EqualError(t, err, "the project backend of this organization belongs to the gavelspace shop: rename it in gavel.yaml, or, if this repository was renamed, remove it from shop")
}

func TestTheRefusalNamesTheProjectByIdWhenItsKeyIsUnknown(t *testing.T) {
	handler := checkgavelspace.NewHandler(fakeOwners{owner: "shop", found: true}, fakeKeys{keys: map[string]string{}})

	err := handler.Execute(context.Background(), query(t, "store"))

	require.ErrorContains(t, err, "the project "+testProject+" of this organization")
}

func TestItSaysWhyItCouldNotTell(t *testing.T) {
	err := handlerOf(fakeOwners{err: errors.New("store down")}).Execute(context.Background(), query(t, "shop"))
	require.ErrorContains(t, err, "check that the project may be judged in gavelspace shop")
	require.ErrorContains(t, err, "store down")

	err = checkgavelspace.NewHandler(fakeOwners{owner: "shop", found: true}, fakeKeys{err: errors.New("keys down")}).Execute(context.Background(), query(t, "store"))
	require.ErrorContains(t, err, "keys down")
	require.NotErrorIs(t, err, checkgavelspace.ErrProjectInAnotherGavelspace)
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { checkgavelspace.NewHandler(nil, fakeKeys{}) })
	assert.Panics(t, func() { checkgavelspace.NewHandler(fakeOwners{}, nil) })
}
