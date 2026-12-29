package preparebaseline_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/preparebaseline"
	"github.com/usegavel/gavel/core/casefile/domain/aggregates/baseline"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/infrastructure/baselinefile"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type onDisk struct {
	workspace  string
	repository *baselinefile.Repository
	command    preparebaseline.Command
}

func brokenBaselineOnDisk(t *testing.T) onDisk {
	t.Helper()
	projects := projectmemory.NewProjectRepository()
	project, err := projectagg.NewProject(testTenant, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//server/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projects.Save(context.Background(), project))
	workspace := t.TempDir()
	dir := filepath.Join(workspace, ".gavel", "baseline", "backend")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "findings"), []byte("<<<<<<< HEAD\nfp-local\n=======\nfp-other\n>>>>>>> branch\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "coverage.json"), []byte("{invalid json"), 0o644))
	input := preparebaseline.ProjectInput{ID: project.ID().String(), Key: "backend", Name: "backend", DefaultBranch: "main"}
	return onDisk{
		workspace:  workspace,
		repository: baselinefile.NewRepository(workspace, getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects))),
		command:    mustCommand(t, []preparebaseline.ProjectInput{input}, testTenant.String()),
	}
}

func (env onDisk) untouched(t *testing.T) {
	t.Helper()
	dir := filepath.Join(env.workspace, ".gavel", "baseline", "backend")
	findings, err := os.ReadFile(filepath.Join(dir, "findings"))
	require.NoError(t, err)
	assert.Equal(t, "<<<<<<< HEAD\nfp-local\n=======\nfp-other\n>>>>>>> branch\n", string(findings))
	coverage, err := os.ReadFile(filepath.Join(dir, "coverage.json"))
	require.NoError(t, err)
	assert.Equal(t, "{invalid json", string(coverage))
}

func TestExecuteWithoutAServerStopsNamingTheBrokenFile(t *testing.T) {
	env := brokenBaselineOnDisk(t)
	handler := preparebaseline.NewHandler(env.repository)

	_, err := handler.Execute(context.Background(), env.command)

	require.ErrorIs(t, err, baseline.ErrBaselineUnreadable)
	assert.Contains(t, err.Error(), ".gavel/baseline/backend/")
}

func TestExecuteWithAServerThatHasABaselineIgnoresTheBrokenFilesAndNeverWritesThem(t *testing.T) {
	env := brokenBaselineOnDisk(t)
	fetcher := &fakeFetcher{baselines: map[string]*preparebaseline.RemoteBaseline{"backend": {Fingerprints: filedAsQuality("fp-server"), HasPrevious: true}}}
	handler := preparebaseline.NewHandler(env.repository, preparebaseline.WithFetcher(fetcher), preparebaseline.WithOnlyTheServerBaseline())

	result, err := handler.Execute(context.Background(), env.command)

	require.NoError(t, err)
	assert.Equal(t, "server", result.Baselines[0].Source)
	main, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	staged, err := env.repository.FindByBranch(context.Background(), testTenant, env.command.Projects()[0].ID, main)
	require.NoError(t, err)
	assert.Equal(t, []string{"fp-server"}, staged.Standing().Fingerprints())
	env.untouched(t)
}

func TestExecuteWithAServerThatHasNoBaselineIgnoresTheBrokenFilesAndNeverWritesThem(t *testing.T) {
	env := brokenBaselineOnDisk(t)
	handler := preparebaseline.NewHandler(env.repository, preparebaseline.WithFetcher(&fakeFetcher{}), preparebaseline.WithOnlyTheServerBaseline())

	result, err := handler.Execute(context.Background(), env.command)

	require.NoError(t, err)
	assert.False(t, result.Baselines[0].HasPrevious)
	main, err := casefilevo.NewBranch("main")
	require.NoError(t, err)
	staged, err := env.repository.FindByBranch(context.Background(), testTenant, env.command.Projects()[0].ID, main)
	require.NoError(t, err)
	assert.True(t, staged.Standing().IsEmpty())
	env.untouched(t)
}
