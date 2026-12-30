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
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	"github.com/usegavel/gavel/core/project/projecttest"
)

type openRun struct {
	cfRepo  *fakeCaseFileRepo
	env     *environment
	project projectagg.Project
	caseF   casefileagg.CaseFile
}

func openRunWithFindings(t *testing.T, fingerprints ...string) openRun {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	projecttest.EnforceGate(t, &project, acceptingAnyFindings(t), time.Now())
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", fingerprints)
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	return openRun{cfRepo: cfRepo, env: env, project: project, caseF: caseF}
}

func acceptingAnyFindings(t *testing.T) gatepolicy.Policy {
	t.Helper()
	const lenient = 1000000
	return gateOf(t, ruleOf(t, "code_quality", gatepolicy.StrategyCountBySeverity,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxError, lenient),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxWarning, lenient),
		gatepolicy.WithThreshold(gatepolicy.ThresholdMaxNote, lenient)))
}

func (run openRun) finalize(t *testing.T, opts ...finalize.Option) (finalize.Result, error) {
	t.Helper()
	return run.finalizeReporting(t, finalize.Reported{Tests: "not_run"}, opts...)
}

func (run openRun) finalizeReporting(t *testing.T, reported finalize.Reported, opts ...finalize.Option) (finalize.Result, error) {
	t.Helper()
	cmd, err := finalize.NewCommand(testTenant.String(), run.caseF.ID().String(), reported, opts...)
	require.NoError(t, err)
	result, err := newHandler(run.cfRepo, run.env).Execute(context.Background(), cmd)
	if err != nil {
		return result, fmt.Errorf("finalize the case file: %w", err)
	}
	return result, nil
}

func TestExecuteRecordsTheBaselineOfTheRunItJudged(t *testing.T) {
	run := openRunWithFindings(t, "fp-1", "fp-2")

	result, err := run.finalize(t)

	require.NoError(t, err)
	require.NoError(t, result.BaselineFailure)
	assert.True(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-1", "fp-2"}, run.env.loaded(t, run.project, "main").Standing().Fingerprints())
}

func TestExecuteRecordsNoBaselineWhenAskedNotTo(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")

	result, err := run.finalize(t, finalize.WithoutBaseline())

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.Zero(t, run.env.saves())
	assert.False(t, casefiletest.HasBaseline(t, run.env.baselines, testTenant, run.project.ID(), "main"))
}

func TestExecuteGivesTheFileCoverageToTheBaseline(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	require.NoError(t, run.caseF.AddEvidence(coverageEvidence(t, 3, 2), time.Now().UTC()))
	run.cfRepo.store[run.caseF.ID().String()] = run.caseF
	file := casefiletest.File(t, "file.go", []int{1, 2}, []int{3})

	_, err := run.finalize(t, finalize.WithFileCoverage([]standing.FileCoverage{file}))

	require.NoError(t, err)
	files := run.env.loaded(t, run.project, "main").Standing().Coverage().Files()
	require.Len(t, files, 1)
	assert.Equal(t, "file.go", files[0].Path())
}

func TestExecuteRecordsTheCoverageOnlyWhenTheCircumstancesLetIt(t *testing.T) {
	cases := map[string]struct {
		reported finalize.Reported
		recorded bool
	}{
		"tests passed":     {reported: finalize.Reported{Tests: "passed"}, recorded: true},
		"tests not run":    {reported: finalize.Reported{Tests: "not_run"}, recorded: true},
		"tests failed":     {reported: finalize.Reported{Tests: "failed"}},
		"tests incomplete": {reported: finalize.Reported{Tests: "incomplete"}},
		"a gap":            {reported: finalize.Reported{Tests: "passed", CoverageGap: "no_data"}},
	}
	for name, scenario := range cases {
		t.Run(name, func(t *testing.T) {
			run := openRunWithFindings(t, "fp-1")
			require.NoError(t, run.caseF.AddEvidence(coverageEvidence(t, 3, 2), time.Now().UTC()))
			run.cfRepo.store[run.caseF.ID().String()] = run.caseF

			_, err := run.finalizeReporting(t, scenario.reported)

			require.NoError(t, err)
			assert.Equal(t, scenario.recorded, run.env.loaded(t, run.project, "main").Standing().Coverage().IsMeasured())
		})
	}
}

func TestExecuteSaysWhenTheBaselineCouldNotBeRecordedAndKeepsTheVerdict(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	run.env.baselines.SaveErr = errors.New("database is down")

	result, err := run.finalize(t)

	require.NoError(t, err)
	require.ErrorIs(t, result.BaselineFailure, run.env.baselines.SaveErr)
	assert.Contains(t, result.BaselineFailure.Error(), "record the baseline")
	assert.NotEmpty(t, result.Verdict.Outcome)
	saved := run.cfRepo.store[run.caseF.ID().String()]
	_, judged := saved.Verdict()
	assert.True(t, judged, "the verdict stays saved so that finalizing again can record the baseline")
}

func TestAFailureToRecordTheBaselineIsInternalWhateverItsCauseWas(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	run.env.baselines.SaveErr = fmt.Errorf("lost the race: %w", failure.New("concurrent update", failure.Conflict))

	result, err := run.finalize(t)

	require.NoError(t, err)
	require.ErrorIs(t, result.BaselineFailure, finalize.ErrBaselineNotRecorded)
	require.ErrorIs(t, result.BaselineFailure, run.env.baselines.SaveErr)
	assert.Equal(t, failure.Internal, failure.Of(result.BaselineFailure))
}

func TestExecuteDoesNotCallItAFailureThatTheRunWasReplacedBeforeItsBaselineWasRecorded(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	run.cfRepo.vanishOnSave = true

	result, err := run.finalize(t)

	require.NoError(t, err)
	assert.NoError(t, result.BaselineFailure)
	assert.NotEmpty(t, result.Verdict.Outcome)
}

func TestExecuteRecordsTheBaselineOfARunBeforeALaterRunOfTheSameCommitReplacesIt(t *testing.T) {
	run := openRunWithFindings(t, "fp-1", "fp-2")
	run.cfRepo.vanishOnReplace = true

	result, err := run.finalize(t)

	require.NoError(t, err)
	require.NoError(t, result.BaselineFailure)
	assert.True(t, result.BaselineCreated)
	assert.Equal(t, []string{"fp-1", "fp-2"}, run.env.loaded(t, run.project, "main").Standing().Fingerprints())
}

func TestExecuteFinalizingAgainRecordsTheBaselineBeforeTheRunIsReplaced(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	run.env.baselines.SaveErr = errors.New("database is down")
	_, err := run.finalize(t)
	require.NoError(t, err)
	run.env.baselines.SaveErr = nil
	run.cfRepo.vanishOnReplace = true

	again, err := run.finalize(t)

	require.NoError(t, err)
	require.NoError(t, again.BaselineFailure)
	assert.Equal(t, []string{"fp-1"}, run.env.loaded(t, run.project, "main").Standing().Fingerprints())
}

func TestExecuteFinalizingAgainAnswersTheStoredVerdictWithoutJudgingAgain(t *testing.T) {
	run := openRunWithFindings(t, "fp-new", "fp-old")
	run.env.baseline(t, run.project, "main", []string{"fp-old", "fp-gone"}, nil, nil, nil)
	first, err := run.finalize(t)
	require.NoError(t, err)
	saves := run.cfRepo.saveCalls

	again, err := run.finalize(t)

	require.NoError(t, err)
	assert.Equal(t, saves, run.cfRepo.saveCalls, "a judged case file is not saved again")
	assert.Equal(t, first.Verdict, again.Verdict)
	assert.Equal(t, first.Counters, again.Counters)
	assert.Equal(t, first.Delta.NewFingerprints, again.Delta.NewFingerprints)
	assert.Equal(t, first.Delta.NewCount, again.Delta.NewCount)
	assert.Equal(t, first.Delta.ExistingCount, again.Delta.ExistingCount)
	assert.Equal(t, first.Delta.FixedCount, again.Delta.FixedCount)
	assert.Empty(t, again.Events, "the events of the judgment were delivered the first time")
}

func TestExecuteFinalizingAgainReplacesTheEarlierRunsAgain(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	_, err := run.finalize(t)
	require.NoError(t, err)

	_, err = run.finalize(t)

	require.NoError(t, err)
	assert.Equal(t, []string{run.caseF.ID().String(), run.caseF.ID().String()}, run.cfRepo.replaced)
}

func TestExecuteFinalizingAgainRecordsTheBaselineThatWasPending(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	run.env.baselines.SaveErr = errors.New("database is down")
	failed, err := run.finalize(t)
	require.NoError(t, err)
	require.Error(t, failed.BaselineFailure)
	run.env.baselines.SaveErr = nil

	again, err := run.finalize(t)

	require.NoError(t, err)
	require.NoError(t, again.BaselineFailure)
	assert.Equal(t, []string{"fp-1"}, run.env.loaded(t, run.project, "main").Standing().Fingerprints())
}

func TestExecuteFinalizingAgainANeverCompleteRunOverPartOfTheProjectStillRecordsNothing(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	run.env.baselines.SaveErr = errors.New("database is down")
	_, err := run.finalize(t, finalize.OverPartOfTheProject())
	require.NoError(t, err)
	run.env.baselines.SaveErr = nil

	again, err := run.finalize(t)

	require.NoError(t, err)
	require.NoError(t, again.BaselineFailure)
	assert.False(t, again.BaselineCreated)
	assert.Zero(t, run.env.saves(), "a run over part of the project never touches a baseline")
}

func TestExecuteFinalizingAgainChangesNothingInTheBaseline(t *testing.T) {
	run := openRunWithFindings(t, "fp-1", "fp-2")
	_, err := run.finalize(t)
	require.NoError(t, err)
	once := run.env.loaded(t, run.project, "main")

	_, err = run.finalize(t)

	require.NoError(t, err)
	twice := run.env.loaded(t, run.project, "main")
	assert.Equal(t, once.Standing(), twice.Standing())
	assert.Equal(t, once.StandsFor(), twice.StandsFor())
}

func TestExecuteFinalizingAgainDoesNotMoveABaselineThatANewerRunMoved(t *testing.T) {
	run := openRunWithFindings(t, "fp-older")
	_, err := run.finalize(t)
	require.NoError(t, err)
	newer := mustCaseFileWithFindings(t, run.project.ID(), "main", []string{"fp-newer"})
	require.NoError(t, run.cfRepo.Save(context.Background(), newer))
	newerCmd, err := finalize.NewCommand(testTenant.String(), newer.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)
	_, err = newHandler(run.cfRepo, run.env).Execute(context.Background(), newerCmd)
	require.NoError(t, err)
	moved := run.env.loaded(t, run.project, "main")
	require.Equal(t, []string{"fp-newer"}, moved.Standing().Fingerprints())

	_, err = run.finalize(t)

	require.NoError(t, err)
	assert.Equal(t, moved.Standing(), run.env.loaded(t, run.project, "main").Standing())
}

func TestExecuteFinalizingAnAbsoluteRunAgainAnswersWithoutChanges(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	env := newEnvironment()
	project := mustProject(t, "test", "test", "//test/...")
	env.seed(t, project)
	caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"}, casefileagg.Absolute())
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)
	_, err = newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)

	again, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.False(t, again.Counters.HasTracking)
	assert.Equal(t, 1, again.Counters.FindingsCount)
}

func TestExecuteLogsWhatItDidNotRecordOfAReplacedRun(t *testing.T) {
	run := openRunWithFindings(t, "fp-1")
	run.cfRepo.vanishOnSave = true
	var logged bytes.Buffer
	cmd, err := finalize.NewCommand(testTenant.String(), run.caseF.ID().String(), finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	_, err = newHandler(run.cfRepo, run.env, finalize.WithLogger(slog.New(slog.NewTextHandler(&logged, nil)))).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Contains(t, logged.String(), "replaced by a later run")
}

func TestExecuteKeepsInTheBaselineWhatTheRunDidNotSubmit(t *testing.T) {
	run := openRunWithFindings(t, "q1")
	run.env.baselineFiling(t, run.project, "main", map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1", "q0"}, evidence.SubtypeSAST: {"s1"}})

	result, err := run.finalize(t)

	require.NoError(t, err)
	require.NoError(t, result.BaselineFailure)
	assert.Equal(t, map[evidence.Subtype][]string{evidence.SubtypeCodeQuality: {"q1"}, evidence.SubtypeSAST: {"s1"}}, run.env.loaded(t, run.project, "main").Standing().Findings().BySubtype())
}
