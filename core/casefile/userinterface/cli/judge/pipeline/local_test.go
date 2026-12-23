package pipeline

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/collectevidence"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	ingestcov "github.com/usegavel/gavel/core/casefile/application/ingestcoverage"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	ingestfind "github.com/usegavel/gavel/core/casefile/application/ingestfindings"
	corejudge "github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/standing"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

const localTenantID = "11111111-1111-1111-1111-111111111111"

type stubFindingsParser struct {
	results []ingestfind.Parsed
}

func (p stubFindingsParser) Parse(_ context.Context, _ []byte) ([]ingestfind.Parsed, error) {
	return p.results, nil
}

type stubCoverageParser struct {
	result ingestcov.Parsed
}

func (p stubCoverageParser) Parse(_ context.Context, _ []byte) (ingestcov.Parsed, error) {
	return p.result, nil
}

func newTestDeps(t *testing.T) (Deps, *projectmemory.ProjectRepository) {
	t.Helper()
	deps, projectRepo, _ := newTestDepsWithBaselines(t)
	return deps, projectRepo
}

func newTestDepsWithBaselines(t *testing.T) (Deps, *projectmemory.ProjectRepository, *casefiletest.Baselines) {
	t.Helper()
	baselines := casefiletest.NewBaselines()
	projectRepo := projectmemory.NewProjectRepository()
	caseFileRepo := casefilememory.NewCaseFileRepository()

	findingsParser := stubFindingsParser{}
	coverageParser := stubCoverageParser{}

	findingsHandler := ingestfind.NewHandler(map[string]ingestfind.Parser{"sarif": findingsParser})
	coverageHandler := ingestcov.NewHandler(map[string]ingestcov.Parser{"lcov": coverageParser})

	classifyHandler := classify.NewHandler(baselines)
	judgeHandler := corejudge.NewHandler(caseFileRepo, judgingPolicies(projectRepo))
	createCFHandler := createcasefile.NewHandler(caseFileRepo, judgingPolicies(projectRepo))
	ingestEvHandler := ingestevidence.NewHandler(caseFileRepo)
	finalizeHandler := finalize.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines, classifyHandler, judgeHandler, nil)
	submitHandler := submit.NewHandler(createCFHandler, ingestEvHandler, finalizeHandler)

	deps := Deps{
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		Submit:   submitHandler,
		Findings: findingsHandler,
		Coverage: coverageHandler,
	}
	return deps, projectRepo, baselines
}

func minimalEvidence() evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "test.sarif",
		CollectedAt: time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC),
	}
}

func TestRunLocal_PassVerdict(t *testing.T) {
	deps, projectRepo := newTestDeps(t)

	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))

	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence()},
	}
	startedAt := time.Date(2025, 6, 20, 10, 0, 0, 0, time.UTC)

	result, err := RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		startedAt, Options{Quick: true},
	)

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.Equal(t, "backend", result.Name)
	assert.Equal(t, "abc123", result.CommitSHA)
	assert.Equal(t, "main", result.Branch)
	assert.Equal(t, startedAt, result.StartedAt)
	assert.True(t, result.FirstRun)
}

func TestRunLocal_WithFindings(t *testing.T) {
	deps, projectRepo := newTestDeps(t)

	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))

	fingerprint, err := finding.NewFingerprintID("fp-001")
	require.NoError(t, err)

	collected := collectevidence.Result{
		Evidences:     []evidencedto.Evidence{minimalEvidence()},
		FindingsCount: 1,
		Findings: []evidencedto.Finding{
			{Tool: "PMD", RuleID: "R1", Severity: "error", FilePath: "a.go", Line: 1, Message: "m", FingerprintID: fingerprint.Value()},
		},
		Fingerprints: []string{fingerprint.Value()},
	}

	result, err := RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), Options{Quick: true},
	)

	require.NoError(t, err)
	assert.Equal(t, 1, result.FindingsCount)
	assert.Len(t, result.Findings, 1)
}

func TestRunLocal_WithCoverage(t *testing.T) {
	deps, projectRepo := newTestDeps(t)

	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))

	collected := collectevidence.Result{
		Evidences:  []evidencedto.Evidence{minimalEvidence()},
		CovPercent: 85.5,
		CoverageByFile: []evidencedto.FileCoverage{
			{FilePath: "pkg/a.go", Covered: []int{1, 2, 3}, Uncovered: []int{4}},
		},
	}

	result, err := RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), Options{Quick: false},
	)

	require.NoError(t, err)
	assert.Equal(t, 85.5, result.CoveragePercent)
	assert.Len(t, result.CoverageByFile, 1)
}

func TestRunLocal_CoverageDiffAgainstBaseline(t *testing.T) {
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)

	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	previous := standing.New(nil, standing.UnknownViolations(), casefiletest.Measured(t, 80.0, casefiletest.File(t, "pkg/a.go", []int{1, 2}, []int{3, 4})))
	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main", previous)

	collected := collectevidence.Result{
		Evidences:  []evidencedto.Evidence{minimalEvidence()},
		CovPercent: 90.0,
		CoverageByFile: []evidencedto.FileCoverage{
			{FilePath: "pkg/a.go", Covered: []int{1, 2, 3}, Uncovered: []int{4}},
		},
	}

	result, err := RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), Options{Quick: false},
	)
	require.NoError(t, err)

	assert.True(t, result.Delta.HasPrevious)
	assert.InDelta(t, 10.0, result.Delta.CoverageDelta, 0.001)
	require.Len(t, result.PreviousCoverageByFile, 1)
	assert.Equal(t, "pkg/a.go", result.PreviousCoverageByFile[0].FilePath)
	assert.Equal(t, []int{1, 2}, result.PreviousCoverageByFile[0].Covered)
	assert.Equal(t, []int{3, 4}, result.PreviousCoverageByFile[0].Uncovered)
}

func TestCollectEvidenceFiles_WithSARIF(t *testing.T) {
	collected := collectevidence.Result{
		RawSARIF: []collectevidence.RawFile{
			{Format: "sarif", Source: "tool.sarif", Data: []byte(`{}`)},
		},
	}

	got := collectEvidenceFiles(collected, "backend")

	require.Len(t, got, 1)
	assert.Equal(t, "sarif", got[0].Format)
	assert.Equal(t, "tool.sarif", got[0].Source)
}

func TestCollectEvidenceFiles_WithSARIFAndLCOV(t *testing.T) {
	collected := collectevidence.Result{
		RawSARIF: []collectevidence.RawFile{
			{Format: "sarif", Source: "tool.sarif", Data: []byte(`{}`)},
		},
		RawLCOV: []byte("SF:a.go\nend_of_record"),
	}

	got := collectEvidenceFiles(collected, "backend")

	require.Len(t, got, 2)
	assert.Equal(t, "sarif", got[0].Format)
	assert.Equal(t, "lcov", got[1].Format)
}

func TestCollectEvidenceFiles_EmptyReturnsEmptyFindingsEvidence(t *testing.T) {
	collected := collectevidence.Result{}

	got := collectEvidenceFiles(collected, "backend")

	require.Len(t, got, 1)
	assert.Equal(t, "sarif", got[0].Format)
	assert.Contains(t, got[0].Source, "backend.empty.sarif")
}

func TestEmptyFindingsEvidence_ProducesValidSARIF(t *testing.T) {
	got := emptyFindingsEvidence("myproject")

	assert.Equal(t, "sarif", got.Format)
	assert.Equal(t, "myproject.empty.sarif", got.Source)
	assert.Contains(t, string(got.Data), `"version":"2.1.0"`)
}

func TestParseEvidence_SARIF(t *testing.T) {
	deps, _ := newTestDeps(t)
	file := evidenceFile{
		Format: "sarif",
		Source: "tool.sarif",
		Data:   []byte(`{"runs":[{"tool":{"driver":{"name":"test"}},"results":[]}]}`),
	}

	got, err := parseEvidence(context.Background(), deps, file)

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "code_quality", got.Subtype)
}

func TestParseEvidence_LCOV(t *testing.T) {
	deps, _ := newTestDeps(t)
	file := evidenceFile{
		Format: "lcov",
		Source: "coverage.lcov",
		Data:   []byte("SF:a.go\nDA:1,1\nDA:2,0\nend_of_record\n"),
	}

	got, err := parseEvidence(context.Background(), deps, file)

	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "coverage", got.Subtype)
}

func TestParseEvidence_SourceReturnsNil(t *testing.T) {
	deps, _ := newTestDeps(t)
	file := evidenceFile{Format: "source", Source: "source.go", Data: nil}

	got, err := parseEvidence(context.Background(), deps, file)

	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestParseEvidence_UnknownFormatReturnsError(t *testing.T) {
	deps, _ := newTestDeps(t)
	file := evidenceFile{Format: "xml", Source: "report.xml", Data: []byte("<xml/>")}

	_, err := parseEvidence(context.Background(), deps, file)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown evidence format")
}

func TestRunLocal_SubmitNewCommandError(t *testing.T) {
	deps, _ := newTestDeps(t)

	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence()},
	}

	_, err := RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, "not-a-uuid", "backend", "abc123", "main",
		time.Now(), Options{Quick: true},
	)

	require.Error(t, err)
}

func TestRunLocal_SubmitExecuteError(t *testing.T) {
	deps, _ := newTestDeps(t)

	collected := collectevidence.Result{
		Evidences: []evidencedto.Evidence{minimalEvidence()},
	}

	_, err := RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, "550e8400-e29b-41d4-a716-446655440000", "backend", "abc123", "main",
		time.Now(), Options{Quick: true},
	)

	require.Error(t, err)
}

func TestRunProject_NoServerDelegatesToLocal(t *testing.T) {
	deps, projectRepo := newTestDeps(t)

	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))

	result, err := RunProject(
		context.Background(), deps, "/workspace",
		collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}},
		localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), Options{Quick: true},
	)

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	assert.False(t, result.ServerFailed)
}

func TestMapSubmitResult_ExposesToolFailuresWithProvenance(t *testing.T) {
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{
		{Subtype: "tool_execution", ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{
			{Tool: "shellcheck", Reason: "no SARIF produced", Provenance: "bridge"},
		}}},
	}}

	result := mapSubmitResult(submit.Result{}, collected, "payments", Options{})

	require.Len(t, result.ToolFailures, 1)
	assert.Equal(t, "shellcheck", result.ToolFailures[0].Tool)
	assert.Equal(t, "bridge", result.ToolFailures[0].Provenance)
}

func TestParseEvidence_KeepsBridgeProvenanceOfRawSARIF(t *testing.T) {
	deps, _ := newTestDeps(t)
	fingerprint, err := finding.NewFingerprintID("fp")
	require.NoError(t, err)
	deps.Findings = ingestfind.NewHandler(map[string]ingestfind.Parser{"sarif": stubFindingsParser{results: []ingestfind.Parsed{
		{RuleID: "r", Severity: finding.SeverityWarning, FilePath: "a.sh", Line: 1, FingerprintID: fingerprint},
	}}})
	file := evidenceFile{Format: "sarif", Source: "shellcheck", Data: []byte(`{}`), Provenance: "bridge"}

	got, err := parseEvidence(context.Background(), deps, file)

	require.NoError(t, err)
	require.Len(t, got.Findings, 1)
	assert.Equal(t, "bridge", got.Findings[0].Provenance)
	assert.Equal(t, "shellcheck", got.Findings[0].Tool)
}

func runLocalWithOptions(t *testing.T, opts Options) Result {
	t.Helper()
	deps, projectRepo := newTestDeps(t)
	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "backend"), projecttest.Name(t, "backend"), projecttest.TargetPattern(t, "//backend/..."))
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}}

	result, err := RunLocal(
		context.Background(), deps, "/workspace",
		collected, localTenantID, project.ID().String(), "backend", "abc123", "main",
		time.Now(), opts,
	)
	require.NoError(t, err)
	return result
}

func TestRunLocal_FirstRunHintWhenBaselineWasSaved(t *testing.T) {
	assert.True(t, runLocalWithOptions(t, Options{}).FirstRun)
}

func TestRunLocal_NoFirstRunHintInAbsoluteMode(t *testing.T) {
	assert.False(t, runLocalWithOptions(t, Options{Absolute: true}).FirstRun)
}

func TestRunLocal_NoFirstRunHintWhenBaselineUpdateIsDisabled(t *testing.T) {
	assert.False(t, runLocalWithOptions(t, Options{NoBaselineUpdate: true}).FirstRun)
}

func TestRunLocal_NoFirstRunHintWhenAbsoluteAndBaselineUpdateIsDisabled(t *testing.T) {
	assert.False(t, runLocalWithOptions(t, Options{Absolute: true, NoBaselineUpdate: true}).FirstRun)
}

func TestMapSubmitResult_CoverageWarningsAreTheirOwnMessages(t *testing.T) {
	cases := []struct {
		kind     collectevidence.CoverageWarning
		noData   bool
		want     string
		scenario string
	}{
		{collectevidence.CoverageWarningTestsFailed, true, "", "tests failed, no coverage: the tests ruling and the coverage ruling already say it"},
		{collectevidence.CoverageWarningTestsFailed, false, "coverage is incomplete — some tests failed", "tests failed, coverage partly collected"},
		{collectevidence.CoverageWarningNoTests, true, "no tests found for coverage", "no tests"},
		{collectevidence.CoverageWarningPartial, false, "the coverage run had partial failures — coverage may be incomplete", "partial"},
		{collectevidence.CoverageWarningNone, true, "", "none"},
	}
	for _, scenario := range cases {
		got := mapSubmitResult(submit.Result{}, collectevidence.Result{CoverageWarning: scenario.kind, NoCoverageData: scenario.noData}, "web", Options{})

		assert.Equal(t, scenario.want, got.CoverageWarning, scenario.scenario)
		assert.Empty(t, got.BuildWarning)
	}
}

func TestMapSubmitResult_CarriesNoCoverageData(t *testing.T) {
	got := mapSubmitResult(submit.Result{}, collectevidence.Result{NoCoverageData: true}, "web", Options{})

	assert.True(t, got.NoCoverageData)
}

func projectWithCoverageGate(t *testing.T, projectRepo *projectmemory.ProjectRepository) aggregates.Project {
	t.Helper()
	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."))
	require.NoError(t, err)
	rule, err := gatepolicy.NewRule("coverage", gatepolicy.StrategyMinPercentage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 90))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	project.EnforceGate(gate, time.Now())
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

		result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), Options{Absolute: true})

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

	result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
}

func TestRunLocal_QuickRunReportsTheArchitectureViolations(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project := projectWithCoverageGate(t, projectRepo)
	violation := evidencedto.Violation{Rule: "layer", SourcePkg: "api", TargetPkg: "domain", Message: "forbidden"}
	collected := collectevidence.Result{
		Evidences:       []evidencedto.Evidence{minimalEvidence()},
		ViolationsCount: 1,
		Violations:      []evidencedto.Violation{violation},
	}

	result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, 1, result.ViolationsCount)
	assert.Equal(t, []evidencedto.Violation{violation}, result.Violations)
}

func TestRunLocal_UnmeasuredCoverageShowsNeitherADropToZeroNorABaselineOverwrite(t *testing.T) {
	deps, projectRepo, baselines := newTestDepsWithBaselines(t)
	project := projectWithCoverageGate(t, projectRepo)
	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main", standing.New(nil, standing.UnknownViolations(), casefiletest.Measured(t, 85.0)))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, NoCoverageData: true}

	result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), Options{})

	require.NoError(t, err)
	assert.Zero(t, result.Delta.CoverageDelta)
	percent, measured := casefiletest.LoadBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main").Standing().Coverage().Percent()
	require.True(t, measured)
	assert.InDelta(t, 85.0, percent, 0.001)
}

func TestRunLocal_FailedTestsFailAProjectWithoutAnyCoverageRule(t *testing.T) {
	for name, opts := range map[string]Options{"delta": {}, "absolute": {Absolute: true}} {
		t.Run(name, func(t *testing.T) {
			deps, projectRepo := newTestDeps(t)
			project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."))
			require.NoError(t, err)
			require.NoError(t, projectRepo.Save(context.Background(), project))
			collected := collectevidence.Result{
				Evidences:       []evidencedto.Evidence{minimalEvidence()},
				NoCoverageData:  true,
				CoverageWarning: collectevidence.CoverageWarningTestsFailed,
				Tests:           collectevidence.TestsFailed,
			}

			result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), opts)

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
	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."))
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, NoCoverageData: true, CoverageWarning: collectevidence.CoverageWarningNoTests}

	result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), Options{})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
	for _, ruling := range result.Rulings {
		assert.NotEqual(t, "tests", ruling.Subtype)
	}
}

func TestRunLocal_AnIncompleteTestRunFailsTheTestsRuling(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."))
	require.NoError(t, err)
	require.NoError(t, projectRepo.Save(context.Background(), project))
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, Tests: collectevidence.TestsIncomplete}

	result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), Options{})

	require.NoError(t, err)
	assert.Equal(t, "fail", result.Verdict)
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projects))
}

func projectWithNewCodeCoverageGate(t *testing.T, projectRepo *projectmemory.ProjectRepository) aggregates.Project {
	t.Helper()
	project, err := aggregates.NewProject(tenant.LocalTenantID, projecttest.Key(t, "web"), projecttest.Name(t, "web"), projecttest.TargetPattern(t, "//apps/web/..."))
	require.NoError(t, err)
	rule, err := gatepolicy.NewRule("new_code_coverage", gatepolicy.StrategyMinNewCodeCoverage,
		gatepolicy.WithThreshold(gatepolicy.ThresholdMin, 100))
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	project.EnforceGate(gate, time.Now())
	require.NoError(t, projectRepo.Save(context.Background(), project))
	return project
}

func TestRunLocal_UnmeasuredNewCodeFailsAProjectWithANewCodeCoverageRule(t *testing.T) {
	deps, projectRepo := newTestDeps(t)
	project := projectWithNewCodeCoverageGate(t, projectRepo)
	collected := collectevidence.Result{Evidences: []evidencedto.Evidence{minimalEvidence()}, NewCodeUnmeasured: true}

	result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), Options{Absolute: true})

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

	result, err := RunLocal(context.Background(), deps, "/workspace", collected, localTenantID, project.ID().String(), "web", "abc123", "main", time.Now(), Options{Quick: true})

	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict)
}
