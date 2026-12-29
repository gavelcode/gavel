package finalize_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

type resolutionRun struct {
	result finalize.Result
	saved  casefileagg.CaseFile
	again  func(t *testing.T) finalize.Result
}

func (run resolutionRun) resolvedInTheSavedCaseFile(t *testing.T) int {
	t.Helper()
	found, compared := run.saved.Changes()
	require.True(t, compared)
	return found.ResolvedCount()
}

func runWithEverythingOldGone(t *testing.T, partial, failedTool bool, minResolved int) resolutionRun {
	t.Helper()
	return runWithToolFailure(t, partial, failedTool, false, minResolved)
}

func runWithToolFailure(t *testing.T, partial, failedTool, degraded bool, minResolved int) resolutionRun {
	t.Helper()
	env := newEnvironment()
	gate := minResolvedGate(t, minResolved)
	if minResolved == 0 {
		gate = gateOf(t)
	}
	proj := projectWithGate(t, env, gate)
	oldViolation := mustViolation(t, "layer", "api", "domain", "forbidden import")
	env.baseline(t, proj, "main", []string{"fp-1", "fp-2"}, []string{oldViolation.ID()}, nil, nil)

	caseF := mustCaseFileWithFindings(t, proj.ID(), "main", nil)
	emptyFindings, err := finding.NewContent(evidence.SubtypeCodeQuality, nil)
	require.NoError(t, err)
	emptyEvidence, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "pmd"), emptyFindings, time.Now().UTC())
	require.NoError(t, err)
	require.NoError(t, caseF.AddEvidence(emptyEvidence, time.Now().UTC()))
	addArchitecture(t, &caseF)
	if failedTool {
		failure, err := toolexecution.NewFailure("golangci-lint", "build failed")
		if degraded {
			failure, err = toolexecution.NewDegradedFailure("golangci-lint", "analysed part")
		}
		require.NoError(t, err)
		content, err := toolexecution.NewContent([]toolexecution.Failure{failure})
		require.NoError(t, err)
		ev, err := casefileagg.NewEvidence(evidence.SubtypeToolExecution, casefiletest.Source(t, "golangci-lint"), content, time.Now().UTC())
		require.NoError(t, err)
		require.NoError(t, caseF.AddEvidence(ev, time.Now().UTC()))
	}

	var opts []finalize.Option
	if partial {
		opts = append(opts, finalize.OverPartOfTheProject())
	}
	cfRepo := newFakeCaseFileRepo()
	require.NoError(t, cfRepo.Save(context.Background(), caseF))
	cmd, err := finalize.NewCommand(testTenant.String(), caseF.ID().String(), finalize.Reported{Tests: "not_run"}, opts...)
	require.NoError(t, err)
	result, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
	require.NoError(t, err)
	again := func(t *testing.T) finalize.Result {
		t.Helper()
		answered, err := newHandler(cfRepo, env).Execute(context.Background(), cmd)
		require.NoError(t, err)
		return answered
	}
	return resolutionRun{result: result, saved: cfRepo.store[caseF.ID().String()], again: again}
}

func TestExecuteCountsWhatAWholeCompleteRunResolved(t *testing.T) {
	run := runWithEverythingOldGone(t, false, false, 0)

	assert.Equal(t, 2, run.result.Delta.FixedCount)
	assert.Equal(t, 1, run.result.Delta.FixedViolationsCount)
	assert.Equal(t, 2, run.result.Counters.ResolvedCount)
	assert.Equal(t, 2, run.resolvedInTheSavedCaseFile(t))
	assert.Empty(t, run.result.Delta.WhyFixedUnknown)
}

func TestExecuteSaysNothingWasFixedByARunOverPartOfTheProject(t *testing.T) {
	run := runWithEverythingOldGone(t, true, false, 0)

	assert.Equal(t, "the run is over part of the project", run.result.Delta.WhyFixedUnknown)
	assert.Zero(t, run.result.Delta.FixedCount)
	assert.Zero(t, run.result.Delta.FixedViolationsCount)
	assert.Zero(t, run.result.Counters.ResolvedCount)
	assert.Zero(t, run.resolvedInTheSavedCaseFile(t))
}

func TestExecuteSaysNothingWasFixedByARunWhoseAnalysisDidNotComplete(t *testing.T) {
	run := runWithEverythingOldGone(t, false, true, 0)

	assert.Equal(t, "the analysis is incomplete", run.result.Delta.WhyFixedUnknown)
	assert.Zero(t, run.result.Delta.FixedCount)
	assert.Zero(t, run.result.Delta.FixedViolationsCount)
	assert.Zero(t, run.result.Counters.ResolvedCount)
	assert.Zero(t, run.resolvedInTheSavedCaseFile(t))
}

func TestExecuteSaysAgainWhyWhatWasFixedIsNotKnownWhenARunIsFinalizedAgain(t *testing.T) {
	cases := map[string]struct {
		partial, failedTool bool
		why                 string
	}{
		"over part of the project": {partial: true, why: "the run is over part of the project"},
		"incomplete analysis":      {failedTool: true, why: "the analysis is incomplete"},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			run := runWithEverythingOldGone(t, each.partial, each.failedTool, 0)

			again := run.again(t)

			assert.Equal(t, each.why, again.Delta.WhyFixedUnknown)
			assert.Zero(t, again.Delta.FixedCount)
		})
	}
}

func TestExecuteDoesNotSayWhyWhenAWholeCompleteRunIsFinalizedAgain(t *testing.T) {
	run := runWithEverythingOldGone(t, false, false, 0)

	again := run.again(t)

	assert.Empty(t, again.Delta.WhyFixedUnknown)
	assert.Equal(t, 2, again.Delta.FixedCount)
}

func TestExecuteDoesNotEvaluateMinResolvedOverPartOfTheProject(t *testing.T) {
	run := runWithEverythingOldGone(t, true, false, 5)

	assert.Equal(t, "pass", run.result.Verdict.Outcome)
}

func TestExecuteFailsMinResolvedWhenTheAnalysisDidNotComplete(t *testing.T) {
	run := runWithEverythingOldGone(t, false, true, 1)

	assert.Equal(t, "fail", run.result.Verdict.Outcome)
	var detail string
	for _, ruling := range run.result.Verdict.Rulings {
		if ruling.Subtype == "code_quality" {
			detail = ruling.Detail
		}
	}
	assert.Equal(t, "resolved 0 (min 1)", detail)
}

func TestExecutePassesMinResolvedOnAWholeCompleteRun(t *testing.T) {
	run := runWithEverythingOldGone(t, false, false, 2)

	assert.Equal(t, "pass", run.result.Verdict.Outcome)
}

func TestExecuteHasNoPreviousViolationsWithoutABaselineThatKnewThem(t *testing.T) {
	newViolation := mustViolation(t, "layer", "api", "domain", "forbidden import")
	tests := map[string]struct {
		seed func(*testing.T, *environment, projectagg.Project)
		want bool
	}{
		"no baseline at all": {seed: func(*testing.T, *environment, projectagg.Project) {}, want: false},
		"a baseline that listed findings only": {seed: func(t *testing.T, env *environment, project projectagg.Project) {
			t.Helper()
			casefiletest.SeedBaseline(t, env.baselines, testTenant, project.ID(), "main",
				standing.New(casefiletest.Findings([]string{"fp-1"}), standing.UnknownViolations(), standing.Unmeasured()))
		}, want: false},
		"a baseline that knew its violations": {seed: func(t *testing.T, env *environment, project projectagg.Project) {
			t.Helper()
			env.baseline(t, project, "main", []string{"fp-1"}, []string{"other-violation"}, nil, nil)
		}, want: true},
	}
	for name, tcase := range tests {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment()
			project := projectWithGate(t, env, gateOf(t))
			tcase.seed(t, env, project)
			caseF := mustCaseFileWithFindings(t, project.ID(), "main", []string{"fp-1"})
			content, err := architecture.NewContent([]architecture.Violation{newViolation})
			require.NoError(t, err)
			archEvidence, err := casefileagg.NewEvidence(evidence.SubtypeArchitecture, casefiletest.Source(t, "archtest"), content, time.Now().UTC())
			require.NoError(t, err)
			require.NoError(t, caseF.AddEvidence(archEvidence, time.Now().UTC()))

			result := executeFinalizeOutcome(t, env, project, caseF)

			assert.Equal(t, tcase.want, result.Delta.HasArchPrevious)
			assert.Equal(t, 1, result.Delta.NewViolationsCount)
		})
	}
}

func TestExecuteSaysNothingWasFixedWhenAToolOnlyAnalysedPartAndStillRecordsTheBaseline(t *testing.T) {
	run := runWithToolFailure(t, false, true, true, 2)

	assert.Zero(t, run.result.Delta.FixedCount)
	assert.Zero(t, run.result.Counters.ResolvedCount)
	assert.Equal(t, "fail", run.result.Verdict.Outcome)
	for _, ruling := range run.result.Verdict.Rulings {
		if ruling.Subtype == "tool_execution" {
			assert.True(t, ruling.Passed)
		}
	}
}

func TestExecuteSaysAToolThatAnalysedOnlyPartLeftTheRulingIncomplete(t *testing.T) {
	run := runWithToolFailure(t, false, true, true, 0)

	states := map[string]string{}
	for _, ruling := range run.result.Verdict.Rulings {
		states[ruling.Subtype] = ruling.State
	}
	assert.Equal(t, "incomplete", states[evidence.SubtypeToolExecution.String()])
}
