package aggregates_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingagg "github.com/usegavel/gavel/core/pleading/domain/aggregates"
	pleadingvo "github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

var (
	testTime   = time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))
)

func validProjectID(t *testing.T) projectvo.ProjectID {
	t.Helper()
	id := projectvo.NewProjectID(uuid.New())
	return id
}

func TestFilePleading(t *testing.T) {
	projectID := validProjectID(t)

	tests := []struct {
		name         string
		number       int
		title        string
		petitioner   string
		sourceBranch string
		targetBranch string
		commitSHA    string
		expectErr    bool
	}{
		{
			name:         "valid pleading",
			number:       42,
			title:        "Add login endpoint",
			petitioner:   "alice",
			sourceBranch: "feature/login",
			targetBranch: "main",
			commitSHA:    "abc123",
			expectErr:    false,
		},
		{
			name:         "zero number rejected",
			number:       0,
			title:        "Title",
			petitioner:   "alice",
			sourceBranch: "feature",
			targetBranch: "main",
			commitSHA:    "abc123",
			expectErr:    true,
		},
		{
			name:         "negative number rejected",
			number:       -1,
			title:        "Title",
			petitioner:   "alice",
			sourceBranch: "feature",
			targetBranch: "main",
			commitSHA:    "abc123",
			expectErr:    true,
		},
		{
			name:         "empty title rejected",
			number:       42,
			title:        "",
			petitioner:   "alice",
			sourceBranch: "feature",
			targetBranch: "main",
			commitSHA:    "abc123",
			expectErr:    true,
		},
		{
			name:         "blank title rejected",
			number:       42,
			title:        "   ",
			petitioner:   "alice",
			sourceBranch: "feature",
			targetBranch: "main",
			commitSHA:    "abc123",
			expectErr:    true,
		},
		{
			name:         "empty source branch rejected",
			number:       42,
			title:        "Title",
			petitioner:   "alice",
			sourceBranch: "",
			targetBranch: "main",
			commitSHA:    "abc123",
			expectErr:    true,
		},
		{
			name:         "empty target branch rejected",
			number:       42,
			title:        "Title",
			petitioner:   "alice",
			sourceBranch: "feature",
			targetBranch: "",
			commitSHA:    "abc123",
			expectErr:    true,
		},
		{
			name:         "empty commitSHA rejected",
			number:       42,
			title:        "Title",
			petitioner:   "alice",
			sourceBranch: "feature",
			targetBranch: "main",
			commitSHA:    "",
			expectErr:    true,
		},
		{
			name:         "empty petitioner allowed",
			number:       42,
			title:        "Title",
			petitioner:   "",
			sourceBranch: "feature",
			targetBranch: "main",
			commitSHA:    "abc123",
			expectErr:    false,
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			plea, err := pleadingagg.FilePleading(testTenant,
				projectID, tcase.number, tcase.title, tcase.petitioner,
				tcase.sourceBranch, tcase.targetBranch, tcase.commitSHA,
			)

			if tcase.expectErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
				return
			}

			require.NoError(t, err)
			assert.True(t, testTenant.Equal(plea.TenantID()))
			assert.True(t, plea.ProjectID().Equal(projectID))
			assert.Equal(t, tcase.number, plea.Number())
			assert.Equal(t, tcase.title, plea.Title())
			assert.Equal(t, tcase.petitioner, plea.Petitioner())
			assert.Equal(t, tcase.sourceBranch, plea.SourceBranch())
			assert.Equal(t, tcase.targetBranch, plea.TargetBranch())
			assert.Equal(t, tcase.commitSHA, plea.CommitSHA())
			assert.True(t, plea.Status().Equal(pleadingvo.StatusOpen))
		})
	}
}

func TestFilePleadingGeneratesUniqueIDs(t *testing.T) {
	projectID := validProjectID(t)

	pleadA, err := pleadingagg.FilePleading(testTenant, projectID, 1, "t1", "alice", "find1", "main", "sha1")
	require.NoError(t, err)

	pleadB, err := pleadingagg.FilePleading(testTenant, projectID, 2, "t2", "alice", "find2", "main", "sha2")
	require.NoError(t, err)

	assert.False(t, pleadA.ID().Equal(pleadB.ID()))
}

func TestPleadingMarkMerged(t *testing.T) {
	projectID := validProjectID(t)
	plea, err := pleadingagg.FilePleading(testTenant, projectID, 7, "t", "alice", "src", "dst", "sha")
	require.NoError(t, err)

	require.NoError(t, plea.MarkMerged(testTime))

	assert.True(t, plea.Status().Equal(pleadingvo.StatusMerged))

	events := plea.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(pleadingagg.Merged)
	require.True(t, ok)
	assert.True(t, plea.ID().Equal(evt.PleadingID()))
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.Equal(t, pleadingagg.EventNameMerged, evt.EventName())
}

func TestPleadingMarkClosed(t *testing.T) {
	projectID := validProjectID(t)
	plea, err := pleadingagg.FilePleading(testTenant, projectID, 7, "t", "alice", "src", "dst", "sha")
	require.NoError(t, err)

	require.NoError(t, plea.MarkClosed(testTime))

	assert.True(t, plea.Status().Equal(pleadingvo.StatusClosed))

	events := plea.Events()
	require.Len(t, events, 1)
	evt, ok := events[0].(pleadingagg.Closed)
	require.True(t, ok)
	assert.True(t, plea.ID().Equal(evt.PleadingID()))
	assert.Equal(t, testTime, evt.OccurredAt())
	assert.Equal(t, pleadingagg.EventNameClosed, evt.EventName())
}

func TestPleadingRejectsIllegalTransitions(t *testing.T) {
	projectID := validProjectID(t)

	tests := []struct {
		name   string
		setup  func(*pleadingagg.Pleading) error
		mutate func(*pleadingagg.Pleading) error
	}{
		{
			name:   "merge after merge",
			setup:  func(plea *pleadingagg.Pleading) error { return plea.MarkMerged(testTime) },
			mutate: func(plea *pleadingagg.Pleading) error { return plea.MarkMerged(testTime) },
		},
		{
			name:   "close after merge",
			setup:  func(plea *pleadingagg.Pleading) error { return plea.MarkMerged(testTime) },
			mutate: func(plea *pleadingagg.Pleading) error { return plea.MarkClosed(testTime) },
		},
		{
			name:   "merge after close",
			setup:  func(plea *pleadingagg.Pleading) error { return plea.MarkClosed(testTime) },
			mutate: func(plea *pleadingagg.Pleading) error { return plea.MarkMerged(testTime) },
		},
		{
			name:   "close after close",
			setup:  func(plea *pleadingagg.Pleading) error { return plea.MarkClosed(testTime) },
			mutate: func(plea *pleadingagg.Pleading) error { return plea.MarkClosed(testTime) },
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			plea, err := pleadingagg.FilePleading(testTenant, projectID, 1, "t", "alice", "src", "dst", "sha")
			require.NoError(t, err)

			require.NoError(t, tcase.setup(&plea))
			plea.ClearEvents()

			err = tcase.mutate(&plea)
			require.Error(t, err)
			assert.ErrorIs(t, err, pleadingagg.ErrInvalidTransition)
			assert.Empty(t, plea.Events(), "no event recorded on illegal transition")
		})
	}
}

func TestReconstitutePleading(t *testing.T) {
	projectID := validProjectID(t)
	validID := pleadingvo.NewPleadingID(uuid.New())

	tests := []struct {
		name         string
		id           pleadingvo.PleadingID
		projectID    projectvo.ProjectID
		number       int
		title        string
		petitioner   string
		sourceBranch string
		targetBranch string
		commitSHA    string
		status       pleadingvo.Status
		expectErr    bool
	}{
		{
			name:         "valid reconstitution open",
			id:           validID,
			projectID:    projectID,
			number:       1,
			title:        "t",
			petitioner:   "alice",
			sourceBranch: "src",
			targetBranch: "dst",
			commitSHA:    "sha",
			status:       pleadingvo.StatusOpen,
			expectErr:    false,
		},
		{
			name:         "valid reconstitution merged",
			id:           validID,
			projectID:    projectID,
			number:       1,
			title:        "t",
			petitioner:   "alice",
			sourceBranch: "src",
			targetBranch: "dst",
			commitSHA:    "sha",
			status:       pleadingvo.StatusMerged,
			expectErr:    false,
		},
		{
			name:         "invariants still enforced on reconstitute",
			id:           validID,
			projectID:    projectID,
			number:       0,
			title:        "t",
			petitioner:   "alice",
			sourceBranch: "src",
			targetBranch: "dst",
			commitSHA:    "sha",
			status:       pleadingvo.StatusOpen,
			expectErr:    true,
		},
	}

	for _, tcase := range tests {
		t.Run(tcase.name, func(t *testing.T) {
			plea, err := pleadingagg.ReconstitutePleading(
				tcase.id, testTenant, tcase.projectID, tcase.number, tcase.title, tcase.petitioner,
				tcase.sourceBranch, tcase.targetBranch, tcase.commitSHA, tcase.status,
			)

			if tcase.expectErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
				return
			}

			require.NoError(t, err)
			assert.True(t, tcase.id.Equal(plea.ID()))
			assert.True(t, testTenant.Equal(plea.TenantID()))
			assert.True(t, tcase.projectID.Equal(plea.ProjectID()))
			assert.Equal(t, tcase.number, plea.Number())
			assert.Equal(t, tcase.title, plea.Title())
			assert.Equal(t, tcase.petitioner, plea.Petitioner())
			assert.Equal(t, tcase.sourceBranch, plea.SourceBranch())
			assert.Equal(t, tcase.targetBranch, plea.TargetBranch())
			assert.Equal(t, tcase.commitSHA, plea.CommitSHA())
			assert.True(t, tcase.status.Equal(plea.Status()))
			assert.Empty(t, plea.Events(), "reconstitution must not record events")
		})
	}
}

func TestFilePleadingRejectsZeroTenant(t *testing.T) {
	_, err := pleadingagg.FilePleading(tenant.TenantID{}, validProjectID(t), 1, "t", "alice", "src", "dst", "sha")
	require.Error(t, err)
	assert.ErrorIs(t, err, pleadingvo.ErrInvalidPleading)
}
