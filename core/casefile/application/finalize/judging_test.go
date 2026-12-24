package finalize_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
)

func gatedProject(t *testing.T, env *environment) projectagg.Project {
	t.Helper()
	project := mustProject(t, "test", "test", "//test/...")
	project.EnforceGate(mustFailingGate(), time.Now())
	env.seed(t, project)
	return project
}

func executeOn(t *testing.T, cfRepo *fakeCaseFileRepo, env *environment, caseFileID string) (finalize.Result, error) {
	t.Helper()
	cmd, err := finalize.NewCommand(testTenant.String(), caseFileID, finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)
	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	if err != nil {
		return result, fmt.Errorf("execute: %w", err)
	}
	return result, nil
}

func TestExecuteClassifiesAgainstTheBaselineOfTheDefaultBranch(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.baseline(t, project, "main", []string{"fp-existing", "fp-resolved"}, nil, nil, nil)
	env.baseline(t, project, "feature", []string{"fp-feature"}, nil, nil, nil)
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "feature", []string{"fp-new", "fp-existing"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	result, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.NoError(t, err)
	assert.True(t, result.Counters.HasTracking)
	assert.Equal(t, 1, result.Counters.NewCount)
	assert.Equal(t, 1, result.Counters.ExistingCount)
	assert.Equal(t, 1, result.Counters.ResolvedCount)
}

func TestExecuteCountsEveryFindingAsNewWhenTheDefaultBranchHasNoBaseline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1", "fp-2"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	result, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.NoError(t, err)
	assert.Equal(t, 2, result.Counters.NewCount)
	assert.Zero(t, result.Counters.ExistingCount)
	assert.Equal(t, "fail", result.Verdict.Outcome)
}

func TestExecuteJudgesOnlyTheFindingsThatAreNew(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	env.baseline(t, project, "main", []string{"fp-1"}, nil, nil, nil)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	result, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome, "a known finding does not trip a zero-tolerance gate")
}

func TestExecuteJudgesAbsoluteWithEveryFinding(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	env.baseline(t, project, "main", []string{"fp-1"}, nil, nil, nil)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"}, casefileagg.Absolute())
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	result, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict.Outcome)
}

func TestExecuteDrainsTheEventsAndPersistsTheVerdict(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	result, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.NoError(t, err)
	assert.NotEmpty(t, result.Events)
	persisted := cfRepo.store[caseF.ID().String()]
	_, judged := persisted.Verdict()
	assert.True(t, judged)
	assert.Empty(t, persisted.Events(), "events are drained before saving")
}

func TestExecuteSavesTheCaseFileOnceAfterJudging(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	before := cfRepo.saveCalls

	_, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.NoError(t, err)
	assert.Equal(t, 1, cfRepo.saveCalls-before)
}

func TestExecuteRefusesToJudgeACaseFileTwice(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	_, err := executeOn(t, cfRepo, env, caseF.ID().String())
	require.NoError(t, err)

	_, err = executeOn(t, cfRepo, env, caseF.ID().String())

	require.ErrorIs(t, err, casefileagg.ErrAlreadyJudged)
}

func TestExecutePropagatesAFailureToSaveTheJudgedCaseFile(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cfRepo.saveErr = errors.New("disk full")

	_, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.ErrorIs(t, err, cfRepo.saveErr)
	assert.Contains(t, err.Error(), "save case file")
	assert.Zero(t, env.saves(), "no baseline is recorded when the verdict was not saved")
}

func TestExecuteReturnsTheCaseFileConflictWithoutRetrying(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	before := cfRepo.saveCalls
	cfRepo.saveErr = casefileagg.ErrConcurrentUpdate

	_, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.ErrorIs(t, err, casefileagg.ErrConcurrentUpdate)
	assert.Equal(t, 1, cfRepo.saveCalls-before)
}

func TestExecuteReplacesTheEarlierRunsOnceTheVerdictIsSaved(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))

	_, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.NoError(t, err)
	assert.Equal(t, []string{caseF.ID().String()}, cfRepo.replaced)
}

func TestExecuteReplacesNothingWhenTheVerdictWasNotSaved(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cfRepo.saveErr = errors.New("disk full")

	_, err := executeOn(t, cfRepo, env, caseF.ID().String())

	require.Error(t, err)
	assert.Empty(t, cfRepo.replaced)
}

func TestExecuteAnswersTheVerdictAndSaysWhenTheEarlierRunsCannotBeReplaced(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := gatedProject(t, env)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cfRepo.replaceErr = errors.New("deadlock")
	var logged bytes.Buffer
	handler := finalize.NewHandler(cfRepo, projectpolicy.NewTranslator(getpolicy.NewHandler(env.projects)), env.baselines, nil,
		finalize.WithLogger(slog.New(slog.NewTextHandler(&logged, nil))))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	result, err := handler.Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.NotEmpty(t, result.Verdict.Outcome)
	assert.Contains(t, logged.String(), "earlier runs of the commit were not replaced")
	assert.Contains(t, logged.String(), "deadlock")
}
