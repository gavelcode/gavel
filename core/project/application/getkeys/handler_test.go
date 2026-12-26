package getkeys_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getkeys"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	keys  map[string]string
	err   error
	calls [][]string
}

func (f *fakeFinder) KeysOf(_ context.Context, _ tenant.TenantID, projectIDs []valueobjects.ProjectID) (map[string]string, error) {
	asked := make([]string, 0, len(projectIDs))
	for _, projectID := range projectIDs {
		asked = append(asked, projectID.String())
	}
	f.calls = append(f.calls, asked)
	return f.keys, f.err
}

func TestNewQueryRejectsAnEmptyTenantAndAnIdThatIsNotAUUID(t *testing.T) {
	_, err := getkeys.NewQuery("", nil)
	require.ErrorIs(t, err, getkeys.ErrInvalidQuery)

	_, err = getkeys.NewQuery(testTenant, []string{"not-a-uuid"})
	require.ErrorIs(t, err, getkeys.ErrInvalidQuery)
}

func TestNewQueryKeepsItsIdsApartFromTheCallersSlice(t *testing.T) {
	ids := []string{uuid.NewString()}
	query, err := getkeys.NewQuery(testTenant, ids)
	require.NoError(t, err)

	ids[0] = "changed"

	assert.NotEqual(t, "changed", query.ProjectIDs()[0])
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { getkeys.NewHandler(nil) })
}

func TestExecuteAsksOnceForEveryIdAndReturnsTheKeys(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{keys: map[string]string{first: "core", second: "web"}}
	query, err := getkeys.NewQuery(testTenant, []string{first, second})
	require.NoError(t, err)

	result, err := getkeys.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, map[string]string{first: "core", second: "web"}, result.Keys)
	assert.Equal(t, [][]string{{first, second}}, finder.calls)
}

func TestExecuteDoesNotAskWhenThereAreNoIds(t *testing.T) {
	finder := &fakeFinder{}
	query, err := getkeys.NewQuery(testTenant, nil)
	require.NoError(t, err)

	result, err := getkeys.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, result.Keys)
	assert.Empty(t, finder.calls)
}

func TestExecuteReportsAFinderFailure(t *testing.T) {
	boom := errors.New("db down")
	query, err := getkeys.NewQuery(testTenant, []string{uuid.NewString()})
	require.NoError(t, err)

	_, err = getkeys.NewHandler(&fakeFinder{err: boom}).Execute(context.Background(), query)

	require.ErrorIs(t, err, boom)
}
