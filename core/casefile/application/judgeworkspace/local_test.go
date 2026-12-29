package judgeworkspace_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/judgeworkspace"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

const localTenantID = "11111111-1111-1111-1111-111111111111"

func newTestDeps(t *testing.T) (judgeworkspace.Deps, *projectmemory.ProjectRepository) {
	t.Helper()
	deps, projectRepo, _ := newTestDepsWithBaselines(t)
	return deps, projectRepo
}

func newTestDepsWithBaselines(t *testing.T) (judgeworkspace.Deps, *projectmemory.ProjectRepository, *casefiletest.Baselines) {
	t.Helper()
	baselines := casefiletest.NewBaselines()
	projectRepo := projectmemory.NewProjectRepository()
	caseFileRepo := casefilememory.NewCaseFileRepository()

	createCFHandler := createcasefile.NewHandler(caseFileRepo, judgingPolicies(projectRepo), casefilememory.LocalRegistry{})
	ingestEvHandler := ingestevidence.NewHandler(caseFileRepo, ingestevidence.DiscardedFileCoverage{})
	finalizeHandler := finalize.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines, recordbaseline.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines))
	submitHandler := submit.NewHandler(createCFHandler, ingestEvHandler, finalizeHandler)

	deps := judgeworkspace.Deps{
		Log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
		Submit: submitHandler,
	}
	return deps, projectRepo, baselines
}

func findingsEvidence(fingerprints ...string) evidencedto.Evidence {
	findings := make([]evidencedto.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		findings = append(findings, evidencedto.Finding{
			Tool:          "test-tool",
			RuleID:        "rule1",
			Severity:      "warning",
			FilePath:      "file.go",
			Line:          1,
			Message:       "test finding",
			FingerprintID: fingerprint,
		})
	}
	return evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "test",
		CollectedAt: time.Now().UTC(),
		Findings:    findings,
	}
}

func minimalEvidence() evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "test.sarif",
		CollectedAt: time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC),
		Findings:    []evidencedto.Finding{},
	}
}

func TestRunLocal_PassVerdict(t *testing.T) {
	deps, projectRepo := newTestDeps(t)

	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))

	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence()},
	}
	startedAt := time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC)

	result, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		startedAt, judgeworkspace.Options{Quick: true},
	)

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Equal(t, "backend", result.Name)
	assert.Equal(t, "abc123", result.CommitSHA)
	assert.Equal(t, "main", result.Branch)
	assert.Equal(t, startedAt, result.StartedAt)
	assert.True(t, result.FirstRun)
}

func TestRunLocal_AFailureToRecordTheBaselineFailsTheRun(t *testing.T) {
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	baselines.SaveErr = errors.New("disk full")
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}}

	_, err = judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC), judgeworkspace.Options{Quick: true},
	)

	require.ErrorIs(t, err, baselines.SaveErr)
	assert.Contains(t, err.Error(), "baseline")
}

func TestRunLocal_WithFindings(t *testing.T) {
	deps, projectRepo := newTestDeps(t)

	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))

	fingerprint, err := finding.NewFingerprintID("fp-001")
	require.NoError(t, err)

	collected := collectevidence.Result{
		Evidences:     []evidencedto.Evidence{findingsEvidence(fingerprint.Value())},
		FindingsCount: 1,
		Findings: []evidencedto.Finding{
			{Tool: "PMD", RuleID: "R1", Severity: "error", FilePath: "a.go", Line: 1, Message: "m", FingerprintID: fingerprint.Value()},
		},
	}

	result, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{Quick: true},
	)

	require.NoError(t, err)
	assert.Equal(t, 1, result.FindingsCount)
	assert.Len(t, result.Findings, 1)
}

func TestRunLocal_WithCoverage(t *testing.T) {
	deps, projectRepo := newTestDeps(t)

	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))

	collected := collectevidence.Result{
		Evidences:  []evidencedto.Evidence{minimalEvidence()},
		CovPercent: 85.5,
		CoverageByFile: []evidencedto.FileCoverage{
			{FilePath: "pkg/a.go", Covered: []int{1, 2, 3}, Uncovered: []int{4}},
		},
	}

	result, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{Quick: false},
	)

	require.NoError(t, err)
	assert.Equal(t, 85.5, result.CoveragePercent)
	assert.Len(t, result.CoverageByFile, 1)
}

func TestRunLocal_ABaselineThatNeverMeasuredCoverageHasNoCoverageDelta(t *testing.T) {
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main", casefiletest.Standing([]string{"fp-1"}, nil))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, CovPercent: 90.0}

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "backend", "abc123", "main", time.Now(), judgeworkspace.Options{})

	require.NoError(t, err)
	assert.True(t, result.Delta.HasPrevious)
	assert.Nil(t, result.Delta.CoverageDelta)
}

func TestRunLocal_CoverageDiffAgainstBaseline(t *testing.T) {
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)

	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	previous := standing.New(standing.UnknownFindings(), standing.UnknownViolations(), casefiletest.Measured(t, 80.0, casefiletest.File(t, "pkg/a.go", []int{1, 2}, []int{3, 4})))
	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main", previous)

	collected := collectevidence.Result{
		Evidences:  []evidencedto.Evidence{minimalEvidence(), measuredEvidence(100, 90)},
		CovPercent: 90.0,
		CoverageByFile: []evidencedto.FileCoverage{
			{FilePath: "pkg/a.go", Covered: []int{1, 2, 3}, Uncovered: []int{4}},
		},
	}

	result, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{Quick: false},
	)
	require.NoError(t, err)

	assert.True(t, result.Delta.HasPrevious)
	require.NotNil(t, result.Delta.CoverageDelta)
	assert.InDelta(t, 10.0, *result.Delta.CoverageDelta, 0.001)
	require.Len(t, result.PreviousCoverageByFile, 1)
	assert.Equal(t, "pkg/a.go", result.PreviousCoverageByFile[0].FilePath)
	assert.Equal(t, []int{1, 2}, result.PreviousCoverageByFile[0].Covered)
	assert.Equal(t, []int{3, 4}, result.PreviousCoverageByFile[0].Uncovered)
}

func measuredEvidence(total, covered int) evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "go-test",
		CollectedAt: time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC),
		Coverage:    &evidencedto.Coverage{TotalLines: total, CoveredLines: covered},
	}
}

func TestRunLocal_SubmitNewCommandError(t *testing.T) {
	deps, _ := newTestDeps(t)

	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence()},
	}

	_, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, "not-a-uuid", "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{Quick: true},
	)

	require.Error(t, err)
}

func TestRunLocal_SubmitExecuteError(t *testing.T) {
	deps, _ := newTestDeps(t)

	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence()},
	}

	_, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, "550e8400-e29b-41d4-a716-446655440000", "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{Quick: true},
	)

	require.Error(t, err)
}

func TestRunProject_NoServerDelegatesToLocal(t *testing.T) {
	deps, projectRepo := newTestDeps(t)

	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))

	result, err := judgeworkspace.RunProject(
		context.Background(), deps, "/workspace",
		collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}},
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{Quick: true},
	)

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
}

func TestMapSubmitResult_ExposesToolFailuresWithProvenance(t *testing.T) {
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{
		{Subtype: "tool_execution", ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{
			{Tool: "shellcheck", Reason: "no SARIF produced", Provenance: "bridge"},
		}}},
	}}

	result := judgeworkspace.MapSubmitResult(submit.Result{}, collected, "payments", judgeworkspace.Options{})

	require.Len(t, result.ToolFailures, 1)
	assert.Equal(t, "shellcheck", result.ToolFailures[0].Tool)
	assert.Equal(t, "bridge", result.ToolFailures[0].Provenance)
}

func runLocalWithOptions(t *testing.T, opts judgeworkspace.Options) judgeworkspace.ProjectResult {
	t.Helper()
	deps, projectRepo := newTestDeps(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}}

	result, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), opts,
	)
	require.NoError(t, err)
	return result
}

func TestRunLocal_FirstRunHintWhenBaselineWasSaved(t *testing.T) {
	assert.True(t, runLocalWithOptions(t, judgeworkspace.Options{}).FirstRun)
}

func TestRunLocal_NoFirstRunHintInAbsoluteMode(t *testing.T) {
	assert.False(t, runLocalWithOptions(t, judgeworkspace.Options{Absolute: true}).FirstRun)
}

func TestRunLocal_NoFirstRunHintWhenBaselineUpdateIsDisabled(t *testing.T) {
	assert.False(t, runLocalWithOptions(t, judgeworkspace.Options{NoBaselineUpdate: true}).FirstRun)
}

func TestRunLocal_NoFirstRunHintWhenAbsoluteAndBaselineUpdateIsDisabled(t *testing.T) {
	assert.False(t, runLocalWithOptions(t, judgeworkspace.Options{Absolute: true, NoBaselineUpdate: true}).FirstRun)
}

func TestMapSubmitResult_CoverageWarningsAreTheirOwnNotes(t *testing.T) {
	cases := []struct {
		kind     collectevidence.CoverageWarning
		noData   bool
		want     []judgeworkspace.CoverageNote
		scenario string
	}{
		{collectevidence.CoverageWarningTestsFailed, true, nil, "tests failed, no coverage: the tests ruling and the coverage ruling already say it"},
		{collectevidence.CoverageWarningTestsFailed, false, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageIncompleteTestsFailed}}, "tests failed, coverage partly collected"},
		{collectevidence.CoverageWarningNoTests, true, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageNoTests}}, "no tests"},
		{collectevidence.CoverageWarningPartial, false, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageRunPartial}}, "partial"},
		{collectevidence.CoverageWarningNone, true, nil, "none"},
	}
	for _, scenario := range cases {
		got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{CoverageWarning: scenario.kind, NoCoverageData: scenario.noData}, "web", judgeworkspace.Options{})

		assert.Equal(t, scenario.want, got.CoverageNotes, scenario.scenario)
		assert.Empty(t, got.BuildWarning)
	}
}

func TestMapSubmitResult_TestsThatFailedAndLeftNoCoverageMakeTheCoverageIncomplete(t *testing.T) {
	lost := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{CoverageWarning: collectevidence.CoverageWarningTestsFailed, NoCoverageData: true}, "web", judgeworkspace.Options{})
	noTests := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{CoverageWarning: collectevidence.CoverageWarningNone, NoCoverageData: true}, "web", judgeworkspace.Options{})

	assert.True(t, lost.CoverageIncomplete())
	assert.False(t, noTests.CoverageIncomplete())
}

func TestMapSubmitResult_AReportWithNoLineToCountIsNotedBecauseNoRulingSaysIt(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{CoverageEmpty: true}, "web", judgeworkspace.Options{})

	assert.Equal(t, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageNothingToCount}}, got.CoverageNotes)
}

func TestMapSubmitResult_TheCoverageNoteCarriesTheReason(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{CoverageWarning: collectevidence.CoverageWarningPartial, CoverageReason: "//pkg:lib did not build"}, "web", judgeworkspace.Options{})

	assert.Equal(t, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageRunPartial, Reason: "//pkg:lib did not build"}}, got.CoverageNotes)
}

func TestMapSubmitResult_NotesWhenTheChangedLinesCouldNotBeDetermined(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{NewCodeUnmeasured: true}, "web", judgeworkspace.Options{})

	assert.Equal(t, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.ChangedLinesUndetermined}}, got.CoverageNotes)
}

func TestMapSubmitResult_NotesThatTheBranchOfTheChangedLinesIsNotThere(t *testing.T) {
	collected := collectevidence.Result{NewCodeUnmeasured: true, NewCodeBranchMissing: true, NewCodeReason: "no common history"}

	got := judgeworkspace.MapSubmitResult(submit.Result{}, collected, "web", judgeworkspace.Options{})

	assert.Equal(t, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.ChangedLinesBranchMissing, Reason: "no common history"}}, got.CoverageNotes)
}

func TestMapSubmitResult_NotesThatTheTestRunDidNotComplete(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{Tests: collectevidence.TestsIncomplete}, "web", judgeworkspace.Options{})

	assert.Equal(t, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.TestRunIncomplete}}, got.CoverageNotes)
}

func TestMapSubmitResult_KeepsTheNotesInTheOrderTheyHappen(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{CoverageWarning: collectevidence.CoverageWarningPartial, Tests: collectevidence.TestsIncomplete}, "web", judgeworkspace.Options{})

	assert.Equal(t, []judgeworkspace.CoverageNote{{Kind: judgeworkspace.CoverageRunPartial}, {Kind: judgeworkspace.TestRunIncomplete}}, got.CoverageNotes)
}

func TestMapSubmitResult_SaysNothingExtraWhenNothingWentWrong(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{Tests: collectevidence.TestsPassed}, "web", judgeworkspace.Options{})

	assert.Empty(t, got.CoverageNotes)
}

func TestMapSubmitResult_CarriesNoCoverageData(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{NoCoverageData: true}, "web", judgeworkspace.Options{})

	assert.True(t, got.NoCoverageData)
}

func projectWithCoverageGate(t *testing.T, projectRepo *projectmemory.ProjectRepository) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."), projecttest.Moment)
	require.NoError(t, err)
	rule, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	require.NoError(t, projectRepo.Save(context.Background(), project))
	return project
}

func TestRunLocal_UnmeasuredCoverageFailsAProjectWithACoverageRule(t *testing.T) {
	reasons := map[collectevidence.CoverageWarning]string{
		collectevidence.CoverageWarningTestsFailed: "coverage was not measured: tests failed during the coverage run",
		collectevidence.CoverageWarningNoTests:     "coverage was not measured: no tests found",
		collectevidence.CoverageWarningNone:        "coverage was not measured: no coverage data",
	}
	for warning, detail := range reasons {
		deps, projectRepo := newTestDeps(t)
		project := projectWithCoverageGate(t, projectRepo)
		collected := collectevidence.Result{
			Evidences:       []evidencedto.Evidence{minimalEvidence()},
			NoCoverageData:  true,
			CoverageWarning: warning,
		}

		result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{Absolute: true})

		require.NoError(t, err)
		assert.Equal(t, "fail", result.Verdict)
		require.NotEmpty(t, result.Rulings)
		var coverageDetail string
		for _, ruling := range result.Rulings {
			if ruling.Subtype == "coverage" {
				assert.False(t, ruling.Passed)
				coverageDetail = ruling.Detail
			}
		}
		assert.Equal(t, detail, coverageDetail)
	}
}

func TestRunLocal_QuickRunDoesNotEvaluateTheCoverageRule(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project := projectWithCoverageGate(t, projectRepo)
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}}

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
}

func TestRunLocal_QuickRunReportsTheArchitectureViolations(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project := projectWithCoverageGate(t, projectRepo)
	violation := evidencedto.Violation{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"}
	collected := collectevidence.Result{
		Evidences:       []evidencedto.Evidence{minimalEvidence(), *architectureEvidence(violation)},
		ViolationsCount: 1,
		Violations:      []evidencedto.Violation{violation},
	}

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, 1, result.ViolationsCount)
	assert.Equal(t, []evidencedto.Violation{violation}, result.Violations)
}

func TestRunLocal_UnmeasuredCoverageShowsNeitherADropToZeroNorABaselineOverwrite(t *testing.T) {
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)
	project := projectWithCoverageGate(t, projectRepo)
	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main", standing.New(standing.UnknownFindings(), standing.UnknownViolations(), casefiletest.Measured(t, 85.0)))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, NoCoverageData: true}

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{})

	require.NoError(t, err)
	assert.Nil(t, result.Delta.CoverageDelta, "nothing was compared")
	percent, measured := casefiletest.LoadBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main").Standing().Coverage().Percent()
	require.True(t, measured)
	assert.InDelta(t, 85.0, percent, 0.001)
}

func TestRunLocal_FailedTestsFailAProjectWithoutAnyCoverageRule(t *testing.T) {
	for name, opts := range map[string]judgeworkspace.Options{"delta": {}, "absolute": {Absolute: true}} {
		t.Run(name, func(t *testing.T) {
			deps, projectRepo := newTestDeps(t)
			project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."), projecttest.Moment)
			require.NoError(t, err)
			require.NoError(t, projectRepo.Save(context.Background(), project))
			collected := collectevidence.Result{
				Evidences:       []evidencedto.Evidence{minimalEvidence()},
				NoCoverageData:  true,
				CoverageWarning: collectevidence.CoverageWarningTestsFailed,
				Tests:           collectevidence.TestsFailed,
			}

			result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), opts)

			require.NoError(t, err)
			assert.Equal(t, "fail", result.Verdict)
			var detail string
			for _, ruling := range result.Rulings {
				if ruling.Subtype == "tests" {
					detail = ruling.Detail
				}
			}
			assert.Equal(t, "tests failed", detail)
		})
	}
}

func TestRunLocal_NoTestsFoundDoesNotFailTheTestsRuling(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, NoCoverageData: true, CoverageWarning: collectevidence.CoverageWarningNoTests}

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	for _, ruling := range result.Rulings {
		assert.NotEqual(t, "tests", ruling.Subtype)
	}
}

func TestRunLocal_AnIncompleteTestRunFailsTheTestsRuling(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, Tests: collectevidence.TestsIncomplete}

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{})

	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict)
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
}

func projectWithNewCodeCoverageGate(t *testing.T, projectRepo *projectmemory.ProjectRepository) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."), projecttest.Moment)
	require.NoError(t, err)
	rule, err := gatepolicy.NewRule("new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 100))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	require.NoError(t, projectRepo.Save(context.Background(), project))
	return project
}

func TestRunLocal_UnmeasuredNewCodeFailsAProjectWithANewCodeCoverageRule(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project := projectWithNewCodeCoverageGate(t, projectRepo)
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, NewCodeUnmeasured: true}

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{Absolute: true})

	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict)
	var detail string
	for _, ruling := range result.Rulings {
		if ruling.Subtype == "new_code_coverage" {
			detail = ruling.Detail
		}
	}
	assert.Equal(t, "coverage was not measured: "+string(valueobjects.CoverageNewCodeUndetermined), detail)
}

func TestRunLocal_UnmeasuredNewCodeDoesNotChangeTheVerdictOfAProjectWithoutThatRule(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project := projectWithCoverageGate(t, projectRepo)
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, NewCodeUnmeasured: true}

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
}

func TestMapSubmitResult_FindingsDeltaIsNewMinusFixedWhenThereWasABaseline(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPrevious: true, HasPreviousFindings: true, NewCount: 5, FixedCount: 2}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})

	assert.Equal(t, 3, got.Delta.FindingsDelta)
}

func TestMapSubmitResult_FindingsDeltaIsNegativeWhenMoreWereFixedThanIntroduced(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPrevious: true, HasPreviousFindings: true, NewCount: 1, FixedCount: 4}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})

	assert.Equal(t, -3, got.Delta.FindingsDelta)
}

func TestMapSubmitResult_FindingsDeltaIsZeroWithoutABaseline(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPrevious: false, NewCount: 7}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})

	assert.Zero(t, got.Delta.FindingsDelta)
}

func TestMapSubmitResult_TheNetChangeIsNotKnownWhenWhatWasFixedIsNot(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{
		HasPrevious: true, HasPreviousFindings: true, HasArchPrevious: true,
		NewCount: 5, NewViolationsCount: 2, WhyFixedUnknown: "the analysis is incomplete",
	}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})

	assert.Nil(t, got.Delta.FindingsChange())
	assert.Nil(t, got.Delta.ViolationsChange())
}

func TestMapSubmitResult_TheNetChangeIsKnownWhenWhatWasFixedIs(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPrevious: true, HasPreviousFindings: true, NewCount: 5, FixedCount: 2}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})

	require.NotNil(t, got.Delta.FindingsChange())
	assert.Equal(t, 3, *got.Delta.FindingsChange())
}

func TestMapSubmitResult_ViolationsDeltaIsNewMinusFixedWhenThereWereViolationsToCompareWith(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasArchPrevious: true, NewViolationsCount: 2, FixedViolationsCount: 5}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})

	assert.Equal(t, -3, got.Delta.ViolationsDelta)
}

func TestMapSubmitResult_ViolationsDeltaIsZeroWithoutAnArchitectureBaseline(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasArchPrevious: false, NewViolationsCount: 2}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})

	assert.Zero(t, got.Delta.ViolationsDelta)
}

func TestRunLocal_ARunOverPartOfTheProjectFixesNothingWhateverTheBaselineHad(t *testing.T) {
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main", casefiletest.Standing([]string{"fp-1", "fp-2", "fp-3"}, nil))
	collected := collectevidence.Result{FindingsCount: 1, Evidences: []evidencedto.Evidence{findingsEvidence("fp-1")}}

	result, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{NoBaselineUpdate: true, PartOfTheProject: true},
	)

	require.NoError(t, err)
	assert.True(t, result.Delta.HasPrevious)
	assert.Zero(t, result.Delta.FixedCount)
	assert.Equal(t, "the run is over part of the project", result.Delta.WhyFixedUnknown)
	assert.Zero(t, result.Delta.NewCount)
	assert.Zero(t, result.Delta.FindingsDelta)
	assert.Equal(t, 1, result.Delta.ExistingCount)
}

func TestMapSubmitResult_CarriesWhyWhatWasFixedIsNotKnown(t *testing.T) {
	submitted := submit.Result{Delta: finalize.Delta{HasPrevious: true, HasPreviousFindings: true, WhyFixedUnknown: "the analysis is incomplete"}}

	got := judgeworkspace.MapSubmitResult(submitted, collectevidence.Result{}, "web", judgeworkspace.Options{})

	assert.Equal(t, "the analysis is incomplete", got.Delta.WhyFixedUnknown)
}

func TestRunLocal_AWholeProjectRunStillCountsWhatItFixed(t *testing.T) {
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main", casefiletest.Standing([]string{"fp-1", "fp-2", "fp-3"}, nil))
	collected := collectevidence.Result{FindingsCount: 1, Evidences: []evidencedto.Evidence{findingsEvidence("fp-1")}}

	result, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), judgeworkspace.Options{NoBaselineUpdate: true},
	)

	require.NoError(t, err)
	assert.Equal(t, 2, result.Delta.FixedCount)
	assert.Equal(t, -2, result.Delta.FindingsDelta)
}

func TestMapSubmitResult_EveryViolationIsKeptAndCountedOnceWhateverTheFilesAndTheBaseline(t *testing.T) {
	collected := collectevidence.Result{Violations: []evidencedto.Violation{
		{Rule: "r", SourcePkg: "ui/a", TargetPkg: "infra/x", SourceLayer: "ui", TargetLayer: "infra", Message: "a.go imports infra/x"},
		{Rule: "r", SourcePkg: "ui/a", TargetPkg: "infra/x", SourceLayer: "ui", TargetLayer: "infra", Message: "b.go imports infra/x"},
		{Rule: "r", SourcePkg: "ui/b", TargetPkg: "infra/x", SourceLayer: "ui", TargetLayer: "infra", Message: "c.go imports infra/x"},
	}}
	newOne := collected.Violations[2].ID()
	cases := map[string]struct {
		delta    finalize.Delta
		absolute bool
	}{
		"absolute":                 {absolute: true},
		"compared with a baseline": {delta: finalize.Delta{HasArchPrevious: true, NewViolationIDs: map[string]bool{newOne: true}, NewViolationsCount: 1, ExistingViolationsCount: 1}},
		"nothing of it is new":     {delta: finalize.Delta{HasArchPrevious: true, ExistingViolationsCount: 2}},
		"no baseline to compare":   {delta: finalize.Delta{}},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			got := judgeworkspace.MapSubmitResult(submit.Result{Counters: finalize.Counters{ViolationsCount: 2}, Delta: each.delta}, collected, "web", judgeworkspace.Options{Absolute: each.absolute})

			assert.Equal(t, 2, got.ViolationsCount)
			assert.Len(t, got.Violations, 3)
		})
	}
}

func runLookingAt(t *testing.T, deps judgeworkspace.Deps, project projectagg.Project, commit string, pattern string, evidences ...evidencedto.Evidence) judgeworkspace.ProjectResult {
	t.Helper()
	result, err := judgeworkspace.RunLocal(
		context.Background(), deps, "/workspace",
		collectevidence.Result{Evidences: evidences}, localTenantID, project.ID().String(), "backend", commit, "main",
		time.Now().UTC(), judgeworkspace.Options{Quick: true, TargetPattern: pattern},
	)
	require.NoError(t, err)
	return result
}

func findingIn(file, fingerprint string) evidencedto.Evidence {
	collected := findingsEvidence(fingerprint)
	collected.Findings[0].FilePath = file
	return collected
}

func TestRunLocal_APatternNarrowerThanTheBaselineResolvesNothingOutsideIt(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	runLookingAt(t, deps, project, "c1", "//backend/...", findingIn("backend/web/page.go", "fp-web"), findingIn("backend/api/handler.go", "fp-api"))

	narrower := runLookingAt(t, deps, project, "c2", "//backend/api/...", findingIn("backend/api/handler.go", "fp-api"))

	assert.Zero(t, narrower.Delta.FixedCount)

	wider := runLookingAt(t, deps, project, "c3", "//backend/...", findingIn("backend/web/page.go", "fp-web"), findingIn("backend/api/handler.go", "fp-api"))

	assert.Zero(t, wider.Delta.NewCount)
	assert.Equal(t, 2, wider.Delta.ExistingCount)
}

func TestRunLocal_AFindingFixedInsideThePatternIsResolved(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	runLookingAt(t, deps, project, "c1", "//backend/...", findingIn("backend/web/page.go", "fp-web"), findingIn("backend/api/handler.go", "fp-api"))

	fixed := runLookingAt(t, deps, project, "c2", "//backend/...", findingIn("backend/api/handler.go", "fp-api"))

	assert.Equal(t, 1, fixed.Delta.FixedCount)
}

type circlesOnlyArchitecture struct{}

func (circlesOnlyArchitecture) CollectViolations(context.Context, string, []string, map[string][]string, []string) ([]evidencedto.Evidence, collectevidence.ArchitectureRun, error) {
	return nil, collectevidence.ArchitectureRun{LayerDependencies: []evidencedto.LayerDependency{
		{SourceLayer: "ui", TargetLayer: "domain", SourcePkg: "ui/a", TargetPkg: "domain/b", File: "ui/a/a.go", Line: 3},
		{SourceLayer: "domain", TargetLayer: "ui", SourcePkg: "domain/b", TargetPkg: "ui/a", File: "domain/b/b.go", Line: 9},
	}}, nil
}

func TestRunLocal_DetectCyclesWithoutAnArchitectureToolDoesNotApproveTheArchitectureRule(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."), projecttest.Moment)
	require.NoError(t, err)
	rule, err := gatepolicy.NewRule("architecture", gatepolicy.StrategyMaxViolations, gatepolicy.WithThreshold(gatepolicy.ThresholdMax, 0))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	require.NoError(t, projectRepo.Save(context.Background(), project))
	cmd, err := collectevidence.NewCommand("/workspace", "//apps/web/...", "web", "main", []string{"go"}, true, collectevidence.WithDetectCycles(true))
	require.NoError(t, err)
	collected, err := collectevidence.NewHandler(nil, nil, circlesOnlyArchitecture{}, nil, nil, nil).Execute(context.Background(), cmd)
	require.NoError(t, err)
	collected.Evidences = append(collected.Evidences, findingsEvidence())

	result, err := judgeworkspace.RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), judgeworkspace.Options{Absolute: true})

	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict)
	var detail string
	for _, ruling := range result.Rulings {
		if ruling.Subtype == "architecture" {
			assert.False(t, ruling.Passed)
			detail = ruling.Detail
		}
	}
	assert.Equal(t, "no architecture evidence was submitted", detail)
}

func TestMapSubmitResult_RemembersTheBranchItComparedWithAndTheProjectOfTheServerThatFollowsIt(t *testing.T) {
	got := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{}, "web", judgeworkspace.Options{ComparedBranch: "trunk", ServerURL: "https://gavel.example", ProjectKey: "web-key"})

	assert.Equal(t, "trunk", got.ComparedBranch)
	assert.Equal(t, "web-key", got.ServerProjectKey)
	local := judgeworkspace.MapSubmitResult(submit.Result{}, collectevidence.Result{}, "web", judgeworkspace.Options{ComparedBranch: "main", ProjectKey: "web-key"})
	assert.Empty(t, local.ServerProjectKey)
}
