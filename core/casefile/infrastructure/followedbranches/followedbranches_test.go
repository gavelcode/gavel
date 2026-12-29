package followedbranches_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/infrastructure/followedbranches"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getfollowedbranches"
	"github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

type fakeFinder struct {
	followed []getfollowedbranches.Followed
	err      error
	asked    []string
}

func (f *fakeFinder) FollowedBranchesOf(_ context.Context, _ tenant.TenantID, projectIDs []valueobjects.ProjectID) ([]getfollowedbranches.Followed, error) {
	f.asked = nil
	for _, projectID := range projectIDs {
		f.asked = append(f.asked, projectID.String())
	}
	return f.followed, f.err
}

func TestNewPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { followedbranches.New(nil) })
}

func TestFollowedBranchesOfTranslatesTheAnswerOfTheProjectContext(t *testing.T) {
	first := valueobjects.NewProjectID(uuid.New())
	finder := &fakeFinder{followed: []getfollowedbranches.Followed{{ProjectID: first, Branch: "trunk"}}}
	resolver := followedbranches.New(getfollowedbranches.NewHandler(finder))

	followed, err := resolver.FollowedBranchesOf(context.Background(), testTenant, []valueobjects.ProjectID{first})

	require.NoError(t, err)
	require.Len(t, followed, 1)
	assert.True(t, first.Equal(followed[0].ProjectID))
	assert.Equal(t, "trunk", followed[0].Branch.String())
	assert.Equal(t, []string{first.String()}, finder.asked)
}

func TestFollowedBranchesOfCarriesTheFormerDefaultBranches(t *testing.T) {
	first := valueobjects.NewProjectID(uuid.New())
	finder := &fakeFinder{followed: []getfollowedbranches.Followed{{ProjectID: first, Branch: "main", Former: []string{"master", "bad\nname"}}}}
	resolver := followedbranches.New(getfollowedbranches.NewHandler(finder))

	followed, err := resolver.FollowedBranchesOf(context.Background(), testTenant, nil)

	require.NoError(t, err)
	require.Len(t, followed, 1)
	require.Len(t, followed[0].Former, 1)
	assert.Equal(t, "master", followed[0].Former[0].String())
}

func TestFollowedBranchesOfLeavesOutAProjectWhoseBranchIsBlank(t *testing.T) {
	kept, blank := valueobjects.NewProjectID(uuid.New()), valueobjects.NewProjectID(uuid.New())
	finder := &fakeFinder{followed: []getfollowedbranches.Followed{{ProjectID: blank, Branch: "  "}, {ProjectID: kept, Branch: "main"}}}
	resolver := followedbranches.New(getfollowedbranches.NewHandler(finder))

	followed, err := resolver.FollowedBranchesOf(context.Background(), testTenant, nil)

	require.NoError(t, err)
	require.Len(t, followed, 1)
	assert.True(t, kept.Equal(followed[0].ProjectID))
}

func TestFollowedBranchesOfLeavesOutAProjectWhoseBranchIsRefused(t *testing.T) {
	kept, refused := valueobjects.NewProjectID(uuid.New()), valueobjects.NewProjectID(uuid.New())
	finder := &fakeFinder{followed: []getfollowedbranches.Followed{{ProjectID: refused, Branch: "main\nevil"}, {ProjectID: kept, Branch: "main"}}}
	resolver := followedbranches.New(getfollowedbranches.NewHandler(finder))

	followed, err := resolver.FollowedBranchesOf(context.Background(), testTenant, nil)

	require.NoError(t, err)
	require.Len(t, followed, 1)
	assert.True(t, kept.Equal(followed[0].ProjectID))
}

func TestFollowedBranchesOfReportsAFailure(t *testing.T) {
	boom := errors.New("down")
	resolver := followedbranches.New(getfollowedbranches.NewHandler(&fakeFinder{err: boom}))

	_, err := resolver.FollowedBranchesOf(context.Background(), testTenant, nil)

	require.ErrorIs(t, err, boom)
}
