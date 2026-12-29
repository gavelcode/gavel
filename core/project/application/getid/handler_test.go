package getid_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	"github.com/usegavel/gavel/core/project/application/getid"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	id    string
	err   error
	key   string
	calls int
}

func (f *fakeFinder) IDOf(_ context.Context, _ tenant.TenantID, key string) (string, error) {
	f.calls++
	f.key = key
	return f.id, f.err
}

func TestNewQueryRejectsAnEmptyTenantAndAnEmptyKey(t *testing.T) {
	_, err := getid.NewQuery("", "core")
	require.ErrorIs(t, err, getid.ErrInvalidQuery)

	_, err = getid.NewQuery(testTenant, "  ")
	require.ErrorIs(t, err, getid.ErrInvalidQuery)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { getid.NewHandler(nil) })
}

func TestExecuteAnswersTheIdOfTheKey(t *testing.T) {
	finder := &fakeFinder{id: "11111111-1111-1111-1111-111111111111"}
	query, err := getid.NewQuery(testTenant, "core")
	require.NoError(t, err)

	result, err := getid.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "11111111-1111-1111-1111-111111111111", result.ID)
	assert.Equal(t, "core", finder.key)
	assert.Equal(t, 1, finder.calls)
}

func TestExecuteKeepsTheKindOfAnUnknownProject(t *testing.T) {
	finder := &fakeFinder{err: fmt.Errorf("%w: core", projectagg.ErrProjectNotFound)}
	query, err := getid.NewQuery(testTenant, "core")
	require.NoError(t, err)

	_, err = getid.NewHandler(finder).Execute(context.Background(), query)

	require.ErrorIs(t, err, projectagg.ErrProjectNotFound)
	assert.Equal(t, failure.NotFound, failure.Of(err))
}

func TestExecuteReportsAFailureOfTheFinder(t *testing.T) {
	cause := errors.New("connection lost")
	query, err := getid.NewQuery(testTenant, "core")
	require.NoError(t, err)

	_, err = getid.NewHandler(&fakeFinder{err: cause}).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "project id")
}
