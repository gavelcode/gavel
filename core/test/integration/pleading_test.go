package appintegration_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	pleadingfile "github.com/usegavel/gavel/core/pleading/application/file"
	"github.com/usegavel/gavel/core/pleading/domain/valueobjects"
	mempleading "github.com/usegavel/gavel/core/pleading/infrastructure/memory"
	projectcreate "github.com/usegavel/gavel/core/project/application/create"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	memproject "github.com/usegavel/gavel/core/project/infrastructure/memory"
)

func mustCreateProject(t *testing.T, projectRepo *memproject.ProjectRepository, key string) string {
	t.Helper()
	ctx := context.Background()

	handler := projectcreate.NewHandler(projectRepo)
	cmd, err := projectcreate.NewCommand(testTenant, key, key+"-name", projectcreate.WithTargetPattern("//"+key+"/..."))
	require.NoError(t, err)

	result, err := handler.Execute(ctx, cmd)
	require.NoError(t, err)
	require.NotEmpty(t, result.ProjectID)

	return result.ProjectID
}

type unusedProjects struct{}

func (unusedProjects) IDOf(context.Context, tenant.TenantID, projectvo.Key) (projectvo.ProjectID, error) {
	return projectvo.ProjectID{}, errors.New("these pleadings are filed by project id")
}

type judgedEverywhere struct{ startedAt time.Time }

func (runs judgedEverywhere) JudgedRunOf(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, commit valueobjects.Commit, branch valueobjects.RunBranch) (valueobjects.JudgedRun, bool, error) {
	run, err := valueobjects.NewJudgedRun(commit, branch, runs.startedAt, runs.startedAt)
	if err != nil {
		return valueobjects.JudgedRun{}, false, fmt.Errorf("build the run: %w", err)
	}
	return run, true, nil
}

func TestPleadingLifecycle_FileAndRetrieve(t *testing.T) {
	ctx := context.Background()
	projectRepo := memproject.NewProjectRepository()
	pleadingRepo := mempleading.NewPleadingRepository()
	projectID := mustCreateProject(t, projectRepo, "retrieve-project")
	fileHandler := pleadingfile.NewHandler(pleadingRepo, judgedEverywhere{startedAt: time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)}, unusedProjects{})
	fileCmd, err := pleadingfile.NewCommand(
		testTenant, projectID, 1, "Add login feature", "alice",
		"feature/login", "main", "abc123def456", "feature/login",
	)
	require.NoError(t, err)

	fileResult, err := fileHandler.Execute(ctx, fileCmd)

	require.NoError(t, err)
	assert.True(t, fileResult.Created)
	number, err := valueobjects.NewNumber(1)
	require.NoError(t, err)
	stored, err := pleadingRepo.FindByNumber(ctx, testTenantID, fileCmd.ProjectID(), number)
	require.NoError(t, err)
	assert.Equal(t, stored.ID().String(), fileResult.PleadingID)
	assert.Equal(t, "Add login feature", stored.Proposal().Title().String())
	assert.Equal(t, "alice", stored.Proposal().Petitioner().String())
	assert.Equal(t, "feature/login", stored.Proposal().Source().String())
	assert.Equal(t, "main", stored.Proposal().Target().String())
	assert.Equal(t, "abc123def456", stored.Run().Commit().String())
	assert.Equal(t, "feature/login", stored.Run().Branch().String())
}

func TestPleadingLifecycle_FilingTheNumberAgainAmendsTheSamePleading(t *testing.T) {
	ctx := context.Background()
	projectRepo := memproject.NewProjectRepository()
	pleadingRepo := mempleading.NewPleadingRepository()
	projectID := mustCreateProject(t, projectRepo, "amend-project")
	runs := judgedEverywhere{startedAt: time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)}
	fileHandler := pleadingfile.NewHandler(pleadingRepo, runs, unusedProjects{})
	first, err := pleadingfile.NewCommand(testTenant, projectID, 7, "First", "alice", "feature", "main", "sha-1", "feature")
	require.NoError(t, err)
	filed, err := fileHandler.Execute(ctx, first)
	require.NoError(t, err)

	later := pleadingfile.NewHandler(pleadingRepo, judgedEverywhere{startedAt: runs.startedAt.Add(time.Minute)}, unusedProjects{})
	second, err := pleadingfile.NewCommand(testTenant, projectID, 7, "Second", "alice", "feature", "main", "sha-2", "feature")
	require.NoError(t, err)
	amended, err := later.Execute(ctx, second)

	require.NoError(t, err)
	assert.False(t, amended.Created)
	assert.Equal(t, filed.PleadingID, amended.PleadingID)
	number, err := valueobjects.NewNumber(7)
	require.NoError(t, err)
	stored, err := pleadingRepo.FindByNumber(ctx, testTenantID, first.ProjectID(), number)
	require.NoError(t, err)
	assert.Equal(t, "Second", stored.Proposal().Title().String())
	assert.Equal(t, "sha-2", stored.Run().Commit().String())
}
