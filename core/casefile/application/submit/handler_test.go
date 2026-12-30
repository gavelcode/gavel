package submit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var testTenant = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func TestExecuteReturnsVerdictAndDelta(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	casefiletest.SeedBaseline(t, baselines, testTenant, project.ID(), "main", casefiletest.Standing([]string{"fp-existing", "fp-resolved"}, nil))
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd := mustCommand(t, project.ID().String(), "abc123", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-new", "fp-existing")},
		false,
	)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.NotEmpty(t, result.CaseFileID)
	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.True(t, result.Delta.HasPrevious)
	assert.Equal(t, 1, result.Delta.NewCount)
	assert.Equal(t, 1, result.Delta.FixedCount)
	assert.Equal(t, 1, result.Delta.ExistingCount)
}

func TestExecuteOverPartOfTheProjectFixesNothingAndLeavesTheBaselineAlone(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()
	project := mustProject(t)
	casefiletest.SeedBaseline(t, baselines, testTenant, project.ID(), "main", casefiletest.Standing([]string{"fp-existing", "fp-resolved"}, nil))
	seedProject(t, projRepo, project)
	cmd := mustCommand(t, project.ID().String(), "abc123", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-new", "fp-existing")},
		false,
	).WithoutBaselineUpdate(true).OverPartOfTheProject()

	result, err := newSubmitHandler(cfRepo, projRepo, baselines).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.Equal(t, 1, result.Delta.NewCount)
	assert.Zero(t, result.Delta.FixedCount)
	assert.Zero(t, result.Counters.ResolvedCount)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.Equal(t, []string{"fp-existing", "fp-resolved"}, stored.Standing().Fingerprints())
}

func TestExecuteOverPartOfTheProjectLeavesTheBaselineAloneWithoutBeingTold(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()
	project := mustProject(t)
	casefiletest.SeedBaseline(t, baselines, testTenant, project.ID(), "main", casefiletest.Standing([]string{"fp-existing", "fp-resolved"}, nil))
	seedProject(t, projRepo, project)
	cmd := mustCommand(t, project.ID().String(), "abc123", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-new", "fp-existing")},
		false,
	).OverPartOfTheProject()

	_, err := newSubmitHandler(cfRepo, projRepo, baselines).Execute(context.Background(), cmd)

	require.NoError(t, err)
	stored := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.Equal(t, []string{"fp-existing", "fp-resolved"}, stored.Standing().Fingerprints())
}

func TestExecuteOverPartOfTheProjectSeedsNoBaselineWithoutBeingTold(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()
	project := mustProject(t)
	seedProject(t, projRepo, project)
	cmd := mustCommand(t, project.ID().String(), "abc123", "feature",
		[]evidencedto.Evidence{findingsEvidence("fp-new")},
		false,
	).OverPartOfTheProject()

	result, err := newSubmitHandler(cfRepo, projRepo, baselines).Execute(context.Background(), cmd)

	require.NoError(t, err)
	assert.False(t, result.BaselineCreated)
	assert.False(t, casefiletest.HasBaseline(t, baselines, testTenant, project.ID(), "feature"))
	assert.False(t, casefiletest.HasBaseline(t, baselines, testTenant, project.ID(), "main"))
}

func TestExecuteUpdatesBaselineOnPass(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd := mustCommand(t, project.ID().String(), "abc123", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-1")},
		false,
	)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)

	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.False(t, baseline.Standing().IsEmpty())
	assert.Equal(t, []string{"fp-1"}, baseline.Standing().Fingerprints())
}

func coverageEvidence() evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "test",
		CollectedAt: time.Now().UTC(),
		Coverage:    &evidencedto.Coverage{TotalLines: 3, CoveredLines: 2},
	}
}

func submitWithFileCoverage(t *testing.T, evidences []evidencedto.Evidence) (*casefiletest.Baselines, projectagg.Project) {
	t.Helper()
	return submitWithCoverageOf(t, evidences, []evidencedto.FileCoverage{{FilePath: "file.go", Covered: []int{1, 2}, Uncovered: []int{3}}})
}

func submitWithCoverageOf(t *testing.T, evidences []evidencedto.Evidence, files []evidencedto.FileCoverage) (*casefiletest.Baselines, projectagg.Project) {
	t.Helper()
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd, err := submit.NewCommand(testTenant.String(), project.ID().String(), "abc123", "main", evidences, finalize.Reported{Tests: "not_run"}, files, false, false, time.Now().UTC())
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	return baselines, project
}

func TestExecuteSeedsBaselineWithFileCoverage(t *testing.T) {
	baselines, project := submitWithFileCoverage(t, []evidencedto.Evidence{findingsEvidence("fp-1"), coverageEvidence()})

	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	entries := baseline.Standing().Coverage().Files()
	require.Len(t, entries, 1)
	assert.Equal(t, "file.go", entries[0].Path())
	assert.Equal(t, []int{1, 2}, entries[0].Covered())
	assert.Equal(t, []int{3}, entries[0].Uncovered())
}

func TestExecuteFileCoverageWithoutCoverageEvidenceLeavesTheBaselineWithoutCoverage(t *testing.T) {
	baselines, project := submitWithFileCoverage(t, []evidencedto.Evidence{findingsEvidence("fp-1")})

	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.False(t, baseline.Standing().Coverage().IsMeasured())
	assert.Empty(t, baseline.Standing().Coverage().Files())
}

func TestExecuteWithoutFileCoverageLeavesTheBaselineWithoutFiles(t *testing.T) {
	baselines, project := submitWithCoverageOf(t, []evidencedto.Evidence{findingsEvidence("fp-1"), coverageEvidence()}, nil)

	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.Empty(t, baseline.Standing().Coverage().Files())
}

func TestExecuteKeepsEveryValidFileCoverage(t *testing.T) {
	files := []evidencedto.FileCoverage{
		{FilePath: "pkg/a.go", Covered: []int{1, 2}, Uncovered: []int{3}},
		{FilePath: "pkg/b.go", Covered: []int{1}, Uncovered: []int{2, 3}},
	}
	baselines, project := submitWithCoverageOf(t, []evidencedto.Evidence{findingsEvidence("fp-1"), coverageEvidence()}, files)

	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.Len(t, baseline.Standing().Coverage().Files(), 2)
}

func TestExecuteSkipsFileCoverageWithoutPath(t *testing.T) {
	files := []evidencedto.FileCoverage{
		{FilePath: "", Covered: []int{1}, Uncovered: []int{2}},
		{FilePath: "valid.go", Covered: []int{1}, Uncovered: []int{2}},
	}
	baselines, project := submitWithCoverageOf(t, []evidencedto.Evidence{findingsEvidence("fp-1"), coverageEvidence()}, files)

	entries := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main").Standing().Coverage().Files()
	require.Len(t, entries, 1)
	assert.Equal(t, "valid.go", entries[0].Path())
}

func degradedToolEvidence(tool, reason string) evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "tool_execution",
		Source:      "bazel",
		CollectedAt: time.Now().UTC(),
		ToolExecution: &evidencedto.ToolExecution{Failures: []evidencedto.ToolFailure{{
			Tool: tool, Reason: reason, Degraded: true, Provenance: "catalog",
		}}},
	}
}

func findingsOfTool(tool string, fingerprints ...string) evidencedto.Evidence {
	collected := findingsEvidence(fingerprints...)
	collected.Source = tool
	for index := range collected.Findings {
		collected.Findings[index].Tool = tool
	}
	return collected
}

func submitAgain(t *testing.T, handler *submit.Handler, project projectagg.Project, commit string, evidences []evidencedto.Evidence) submit.Result {
	t.Helper()
	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), commit, "main", evidences, false))
	require.NoError(t, err)
	return result
}

func TestExecuteAToolThatAnalysedNothingResolvesNothingAndTheBaselineKeepsItsDebt(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()
	project := mustProject(t)
	seedProject(t, projRepo, project)
	handler := newSubmitHandler(cfRepo, projRepo, baselines)
	first := submitAgain(t, handler, project, "c1", []evidencedto.Evidence{findingsOfTool("eslint", "fp-debt"), findingsOfTool("golangci-lint", "fp-go")})
	require.Equal(t, "pass", first.Verdict.Outcome)

	second := submitAgain(t, handler, project, "c2", []evidencedto.Evidence{
		findingsOfTool("golangci-lint", "fp-go"),
		degradedToolEvidence("eslint", "analysed nothing in this project: take it out of tooling, or correct the pattern of the project"),
	})

	assert.Equal(t, "fail", second.Verdict.Outcome)
	assert.Zero(t, second.Counters.ResolvedCount)
	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.ElementsMatch(t, []string{"fp-debt", "fp-go"}, baseline.Standing().Fingerprints())
}

func TestExecuteAToolThatReportsNothingBecauseItIsCleanDoesResolveItsDebt(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()
	project := mustProject(t)
	seedProject(t, projRepo, project)
	handler := newSubmitHandler(cfRepo, projRepo, baselines)
	submitAgain(t, handler, project, "c1", []evidencedto.Evidence{findingsOfTool("eslint", "fp-debt"), findingsOfTool("golangci-lint", "fp-go")})

	second := submitAgain(t, handler, project, "c2", []evidencedto.Evidence{findingsOfTool("golangci-lint", "fp-go"), findingsOfTool("eslint")})

	assert.Equal(t, 1, second.Counters.ResolvedCount)
	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.Equal(t, []string{"fp-go"}, baseline.Standing().Fingerprints())
}

func TestExecuteAToolTakenOutOfTheRunResolvesNothingAndTheBaselineKeepsItsDebt(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()
	project := mustProject(t)
	seedProject(t, projRepo, project)
	handler := newSubmitHandler(cfRepo, projRepo, baselines)
	submitAgain(t, handler, project, "c1", []evidencedto.Evidence{findingsOfTool("eslint", "fp-debt"), findingsOfTool("golangci-lint", "fp-go")})

	second := submitAgain(t, handler, project, "c2", []evidencedto.Evidence{findingsOfTool("golangci-lint", "fp-go")})

	assert.Equal(t, "pass", second.Verdict.Outcome)
	assert.Zero(t, second.Counters.ResolvedCount)
	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.ElementsMatch(t, []string{"fp-debt", "fp-go"}, baseline.Standing().Fingerprints())

	third := submitAgain(t, handler, project, "c3", []evidencedto.Evidence{findingsOfTool("golangci-lint", "fp-go"), findingsOfTool("eslint", "fp-debt")})

	assert.Equal(t, 2, third.Delta.ExistingCount)
	assert.Zero(t, third.Delta.NewCount)
}

func TestExecuteGivesTheScopeOfTheRunToTheCaseFile(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	project := mustProject(t)
	seedProject(t, projRepo, project)
	handler := newSubmitHandler(cfRepo, projRepo, casefiletest.NewBaselines())
	cmd := mustCommand(t, project.ID().String(), "c1", "main", []evidencedto.Evidence{findingsOfTool("eslint", "fp-1")}, false).
		LookingAt("//test/web/...", []string{"//test/web/legacy/..."})

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	id, err := casefilevo.ParseCaseFileID(result.CaseFileID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), testTenant, id)
	require.NoError(t, err)
	scope, looked := stored.Scope()
	require.True(t, looked)
	assert.Equal(t, "//test/web/...", scope.Pattern().String())
	assert.Equal(t, []string{"//test/web/legacy/..."}, []string{scope.Excludes()[0].String()})
}

func TestExecuteWithoutAScopeKeepsNone(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	project := mustProject(t)
	seedProject(t, projRepo, project)
	handler := newSubmitHandler(cfRepo, projRepo, casefiletest.NewBaselines())

	result, err := handler.Execute(context.Background(), mustCommand(t, project.ID().String(), "c1", "main", []evidencedto.Evidence{findingsOfTool("eslint", "fp-1")}, false))
	require.NoError(t, err)

	id, err := casefilevo.ParseCaseFileID(result.CaseFileID)
	require.NoError(t, err)
	stored, err := cfRepo.FindByID(context.Background(), testTenant, id)
	require.NoError(t, err)
	_, looked := stored.Scope()
	assert.False(t, looked)
}

func TestExecuteInvalidCommandRejected(t *testing.T) {
	_, err := submit.NewCommand("", "", "sha", "main", nil, finalize.Reported{Tests: "not_run"}, nil, false, false, time.Now())
	assert.ErrorIs(t, err, submit.ErrInvalidCommand)
}

func TestExecuteCreateCaseFileCommandError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd, err := submit.NewCommand(testTenant.String(), project.ID().String(), "abc", "main", []evidencedto.Evidence{findingsEvidence("fp-1")}, finalize.Reported{Tests: "not_run"}, nil, false, false, time.Time{})
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "create case file")
}

func TestExecuteCreateCaseFileError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd := mustCommand(t, "00000000-0000-0000-0000-000000000001", "abc", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-1")},
		false,
	)

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "create case file")
}

func TestExecuteIngestCommandError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd := mustCommand(t, project.ID().String(), "abc", "main",
		nil,
		false,
	)

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ingest evidence")
}

func TestExecuteIngestExecuteError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd := mustCommand(t, project.ID().String(), "abc", "main",
		[]evidencedto.Evidence{{Subtype: "INVALID", Source: "test", CollectedAt: time.Now().UTC()}},
		false,
	)

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ingest evidence")
}

func TestExecuteFinalizeError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	casefiletest.SeedBaseline(t, baselines, testTenant, project.ID(), "main", casefiletest.Standing([]string{"fp-old"}, nil))
	seedProject(t, projRepo, project)

	baselines.FindErr = errors.New("db timeout")

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd := mustCommand(t, project.ID().String(), "abc", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-1")},
		false,
	)

	_, err := handler.Execute(context.Background(), cmd)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "finalize")
}

func TestNewHandlerRejectsNilDeps(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()
	finalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselines))
	createH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), casefilememory.LocalRegistry{})
	ingestH := ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{})

	assert.Panics(t, func() {
		submit.NewHandler(nil, ingestH, finalizeH)
	})
	assert.Panics(t, func() {
		submit.NewHandler(createH, nil, finalizeH)
	})
	assert.Panics(t, func() {
		submit.NewHandler(createH, ingestH, nil)
	})
}

func newSubmitHandler(cfRepo *fakeCaseFileRepo, projRepo *projectmemory.ProjectRepository, baselines *casefiletest.Baselines) *submit.Handler {
	finalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselines))
	createH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), casefilememory.LocalRegistry{})
	ingestH := ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{})
	return submit.NewHandler(createH, ingestH, finalizeH)
}

func seedProject(t *testing.T, repo *projectmemory.ProjectRepository, project projectagg.Project) {
	t.Helper()
	require.NoError(t, repo.Save(context.Background(), project))
}

func mustProject(t *testing.T) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."), projecttest.Moment)
	require.NoError(t, err)
	return p
}

func mustCommand(t *testing.T, projectID, commitSHA, branch string, evidences []evidencedto.Evidence, quick bool) submit.Command {
	t.Helper()
	cmd, err := submit.NewCommand(testTenant.String(), projectID, commitSHA, branch, evidences, finalize.Reported{Tests: "not_run"}, nil, quick, false, time.Now().UTC())
	require.NoError(t, err)
	return cmd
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

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
}
