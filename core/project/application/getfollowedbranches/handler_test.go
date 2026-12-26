package getfollowedbranches_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	followed []getfollowedbranches.Followed
	err      error
	calls    [][]string
}

func (f *fakeFinder) FollowedBranchesOf(_ context.Context, _ tenant.TenantID, projectIDs []valueobjects.ProjectID) ([]getfollowedbranches.Followed, error) {
	asked := make([]string, 0, len(projectIDs))
	for _, projectID := range projectIDs {
		asked = append(asked, projectID.String())
	}
	f.calls = append(f.calls, asked)
	return f.followed, f.err
}

func TestNewQueryRejectsAnEmptyTenantAndAnIdThatIsNotAUUID(t *testing.T) {
	_, err := getfollowedbranches.NewQuery("", nil)
	require.ErrorIs(t, err, getfollowedbranches.ErrInvalidQuery)

	_, err = getfollowedbranches.NewQuery(testTenant, []string{"not-a-uuid"})
	require.ErrorIs(t, err, getfollowedbranches.ErrInvalidQuery)
}

func TestNewQueryKeepsItsIdsApartFromTheCallersSlice(t *testing.T) {
	ids := []string{uuid.NewString()}
	query, err := getfollowedbranches.NewQuery(testTenant, ids)
	require.NoError(t, err)

	ids[0] = "changed"

	assert.NotEqual(t, "changed", query.ProjectIDs()[0])
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { getfollowedbranches.NewHandler(nil) })
}

func TestExecuteAsksOnceForTheIdsAndReturnsTheBranches(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	finder := &fakeFinder{followed: []getfollowedbranches.Followed{{ProjectID: valueobjects.NewProjectID(first), Branch: "trunk"}}}
	query, err := getfollowedbranches.NewQuery(testTenant, []string{first.String(), second.String()})
	require.NoError(t, err)

	result, err := getfollowedbranches.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, finder.followed, result.Followed)
	assert.Equal(t, [][]string{{first.String(), second.String()}}, finder.calls)
}

func TestExecuteWithoutIdsAsksForEveryProjectOfTheTenant(t *testing.T) {
	finder := &fakeFinder{}
	query, err := getfollowedbranches.NewQuery(testTenant, nil)
	require.NoError(t, err)

	_, err = getfollowedbranches.NewHandler(finder).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, [][]string{{}}, finder.calls)
}

func TestExecuteReportsAFinderFailure(t *testing.T) {
	boom := errors.New("db down")
	query, err := getfollowedbranches.NewQuery(testTenant, nil)
	require.NoError(t, err)

	_, err = getfollowedbranches.NewHandler(&fakeFinder{err: boom}).Execute(context.Background(), query)

	require.ErrorIs(t, err, boom)
}
