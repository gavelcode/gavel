package getprojectids_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/gavelspace/application/getprojectids"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	ids []string
	err error
}

func (f fakeFinder) ProjectIDsOf(_ context.Context, _ tenant.TenantID, _ string) ([]string, error) {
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
