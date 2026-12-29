package getprojectids_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/gavelspace/getprojectids"
	gavelspaceagg "github.com/usegavel/gavel/core/project/domain/aggregates/gavelspace"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	ids   []string
	err   error
	asked *[]string
}

func (f fakeFinder) ProjectIDsOf(_ context.Context, _ tenant.TenantID, name string) ([]string, error) {
	if f.asked != nil {
		*f.asked = append(*f.asked, name)
	}
	return f.ids, f.err
}

func TestNewQueryRejectsAnEmptyTenantAndAnEmptyGavelspace(t *testing.T) {
	_, err := getprojectids.NewQuery("", "gavel")
	require.ErrorIs(t, err, getprojectids.ErrInvalidQuery)

	_, err = getprojectids.NewQuery(testTenant, "  ")
	require.ErrorIs(t, err, getprojectids.ErrInvalidQuery)
}

func TestNewQueryNamesTheTenantWhenItIsNotAnId(t *testing.T) {
	_, err := getprojectids.NewQuery("not-a-uuid", "gavel")

	require.ErrorIs(t, err, getprojectids.ErrInvalidQuery)
	assert.ErrorContains(t, err, "tenant id")
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { getprojectids.NewHandler(nil) })
}

func TestExecuteReturnsTheProjectIDsOfTheGavelspace(t *testing.T) {
	query, err := getprojectids.NewQuery(testTenant, "gavel")
	require.NoError(t, err)

	result, err := getprojectids.NewHandler(fakeFinder{ids: []string{"a", "b"}}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, result.ProjectIDs)
}

func TestExecuteReportsAFinderFailure(t *testing.T) {
	boom := errors.New("db down")
	query, err := getprojectids.NewQuery(testTenant, "gavel")
	require.NoError(t, err)

	_, err = getprojectids.NewHandler(fakeFinder{err: boom}).Execute(context.Background(), query)

	require.ErrorIs(t, err, boom)
}

func TestExecuteOfAGavelspaceThatDoesNotExistIsNotFound(t *testing.T) {
	query, err := getprojectids.NewQuery(testTenant, "gavel")
	require.NoError(t, err)
	finder := fakeFinder{err: fmt.Errorf("%w: gavel", gavelspaceagg.ErrGavelspaceNotFound)}

	_, err = getprojectids.NewHandler(finder).Execute(context.Background(), query)

	require.ErrorIs(t, err, gavelspaceagg.ErrGavelspaceNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestAGavelspaceIsAskedForByTheNameTheCommandsKnowItBy(t *testing.T) {
	var asked []string
	query, err := getprojectids.NewQuery(testTenant, " backend ")
	require.NoError(t, err)

	_, err = getprojectids.NewHandler(fakeFinder{asked: &asked}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"backend"}, asked)
}

func TestNewQueryRefusesANameThatCannotBeAGavelspace(t *testing.T) {
	for _, name := range []string{"..", ".", "a\x00b"} {
		_, err := getprojectids.NewQuery(testTenant, name)
		assert.ErrorIs(t, err, getprojectids.ErrInvalidQuery, "%q", name)
	}
}
