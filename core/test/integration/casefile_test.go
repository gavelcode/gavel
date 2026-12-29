package appintegration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/gatepolicy"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestCaseFileSubmitChainFullPipeline(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t, "test", "test", "//test/...")
	projecttest.EnforceGate(t, &project, gatepolicy.Policy{}, time.Now())
	require.NoError(t, projRepo.Save(context.Background(), project))

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	evidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-1", "fp-2"),
		buildCoverageEvidence(100, 85),
	}
	cmd := mustSubmitCommand(t, project.ID().String(), "abc123", "main", evidences,
		false, false)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, "pass", result.Verdict.Outcome)
	assert.Equal(t, 2, result.Counters.FindingsCount)
	require.NotNil(t, result.Counters.CoveragePercent)
	assert.InDelta(t, 85.0, *result.Counters.CoveragePercent, 0.001)
}

func TestCaseFileSubmitChainFailingGate(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t, "test", "test", "//test/...")
	gate := mustZeroToleranceGate(t)
	projecttest.EnforceGate(t, &project, gate, time.Now())
	require.NoError(t, projRepo.Save(context.Background(), project))

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	evidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-1", "fp-2"),
	}
	cmd := mustSubmitCommand(t, project.ID().String(), "abc123", "main", evidences,
		false, false)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, "fail", result.Verdict.Outcome)
	require.NotEmpty(t, result.Verdict.Rulings)
	assert.False(t, result.Verdict.Rulings[0].Passed)
	assert.Contains(t, result.Verdict.Rulings[0].Detail, "2")
}

func TestCaseFileSubmitChainBaselineDelta(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t, "test", "test", "//test/...")
	projecttest.EnforceGate(t, &project, gatepolicy.Policy{}, time.Now())
	require.NoError(t, projRepo.Save(context.Background(), project))

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	firstEvidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-1", "fp-2"),
	}
	firstCmd := mustSubmitCommand(t, project.ID().String(), "abc111", "main", firstEvidences,
		false, false)

	firstResult, err := handler.Execute(context.Background(), firstCmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", firstResult.Verdict.Outcome)

	secondEvidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-2", "fp-3"),
	}
	secondCmd := mustSubmitCommand(t, project.ID().String(), "abc222", "main", secondEvidences,
		false, false)

	secondResult, err := handler.Execute(context.Background(), secondCmd)
	require.NoError(t, err)

	assert.True(t, secondResult.Delta.HasPrevious)
	assert.Equal(t, 1, secondResult.Delta.ExistingCount, "fp-2 existed before")
	assert.Equal(t, 1, secondResult.Delta.NewCount, "fp-3 is new")
	assert.Equal(t, 1, secondResult.Delta.FixedCount, "fp-1 was resolved")
}

func TestCaseFileSubmitChainJudgesWhatTheClientReported(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t, "test", "test", "//test/...")
	projecttest.EnforceGate(t, &project, gatepolicy.Policy{}, time.Now())
	require.NoError(t, projRepo.Save(context.Background(), project))

	createH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), casefilememory.LocalRegistry{})
	ingestH := ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{})
	finalizeH := newFinalizeHandler(cfRepo, projRepo, baselines)

	now := time.Now().UTC()

	createCmd, err := createcasefile.NewCommand(tenant.LocalTenantID.String(), project.ID().String(), "abc123", "main", now)
	require.NoError(t, err)
	createRes, err := createH.Execute(context.Background(), createCmd)
	require.NoError(t, err)

	evidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-1"),
		buildCoverageEvidence(100, 90),
	}
	ingestCmd, err := ingestevidence.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID, evidences)
	require.NoError(t, err)
	_, err = ingestH.Execute(context.Background(), ingestCmd)
	require.NoError(t, err)

	finalizeCmd, err := finalize.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID, finalize.Reported{Tests: "failed"})
	require.NoError(t, err)
	result, err := finalizeH.Execute(context.Background(), finalizeCmd)
	require.NoError(t, err)
	recordCmd, err := recordbaseline.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID)
	require.NoError(t, err)
	_, err = recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselines).Execute(context.Background(), recordCmd)
	require.NoError(t, err)

	assert.Equal(t, "fail", result.Verdict.Outcome, "failed tests fail the verdict")

	stored := casefiletest.LoadBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main")
	assert.False(t, stored.Standing().IsEmpty(), "baseline must be seeded from evidence")
	assert.Equal(t, []string{"fp-1"}, stored.Standing().Fingerprints())
}

func TestCaseFileSubmitChainAbsoluteSkipsDelta(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t, "test", "test", "//test/...")
	projecttest.EnforceGate(t, &project, gatepolicy.Policy{}, time.Now())
	require.NoError(t, projRepo.Save(context.Background(), project))

	casefiletest.SeedBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main", casefiletest.Standing([]string{"fp-existing"}, nil))
	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	evidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-existing", "fp-new"),
	}
	cmd := mustSubmitCommand(t, project.ID().String(), "abc123", "main", evidences,
		false, true)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	assert.Equal(t, finalize.Delta{}, result.Delta, "absolute mode produces zero delta")
	assert.Equal(t, []string{"fp-existing"}, casefiletest.LoadBaseline(t, baselines, tenant.LocalTenantID, project.ID(), "main").Standing().Fingerprints(), "absolute mode must not update the baseline")
}

func TestCaseFileSubmitChainFinalizingAgainAnswersTheStoredVerdict(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t, "test", "test", "//test/...")
	projecttest.EnforceGate(t, &project, gatepolicy.Policy{}, time.Now())
	require.NoError(t, projRepo.Save(context.Background(), project))

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	evidences := []evidencedto.Evidence{
		buildFindingEvidence("fp-1"),
	}
	cmd := mustSubmitCommand(t, project.ID().String(), "abc123", "main", evidences,
		false, false)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)

	finalizeH := newFinalizeHandler(cfRepo, projRepo, baselines)
	finalizeCmd, err := finalize.NewCommand(tenant.LocalTenantID.String(), result.CaseFileID, finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)

	again, err := finalizeH.Execute(context.Background(), finalizeCmd)
	require.NoError(t, err)
	assert.Equal(t, result.Verdict, again.Verdict)
	assert.Equal(t, result.Counters, again.Counters)
}

func newSubmitHandler(cfRepo *fakeCaseFileRepo, projRepo *projectmemory.ProjectRepository, baselines *casefiletest.Baselines) *submit.Handler {
	createH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo), casefilememory.LocalRegistry{})
	ingestH := ingestevidence.NewHandler(cfRepo, ingestevidence.DiscardedFileCoverage{})
	finalizeH := newFinalizeHandler(cfRepo, projRepo, baselines)
	return submit.NewHandler(createH, ingestH, finalizeH)
}

func newFinalizeHandler(cfRepo *fakeCaseFileRepo, projRepo *projectmemory.ProjectRepository, baselines *casefiletest.Baselines) *finalize.Handler {
	return finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, recordbaseline.NewHandler(cfRepo, judgingPolicies(projRepo), baselines))
}

func mustProject(t *testing.T, key, name, target string) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, key), projecttest.Name(t, name), projecttest.TargetPattern(t, target), projecttest.Moment)
	require.NoError(t, err)
	return p
}

func mustSubmitCommand(
	t *testing.T,
	projectID, commitSHA, branch string,
	evidences []evidencedto.Evidence,
	quick, absolute bool,
) submit.Command {
	t.Helper()
	cmd, err := submit.NewCommand(tenant.LocalTenantID.String(), projectID, commitSHA, branch, evidences, finalize.Reported{Tests: "not_run"}, nil, quick, absolute, time.Now().UTC())
	require.NoError(t, err)
	return cmd
}

func mustZeroToleranceGate(t *testing.T) gatepolicy.Policy {
	t.Helper()
	rule, err := gatepolicy.NewRule("code_quality", gatepolicy.StrategyZeroTolerance)
	require.NoError(t, err)
	gate, err := gatepolicy.NewPolicy([]gatepolicy.Rule{rule})
	require.NoError(t, err)
	return gate
}

func buildFindingEvidence(fingerprints ...string) evidencedto.Evidence {
	findings := make([]evidencedto.Finding, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		findings = append(findings, evidencedto.Finding{
			Tool:          "test-tool",
			RuleID:        "test-rule",
			Severity:      "error",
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

func buildCoverageEvidence(totalLines, coveredLines int) evidencedto.Evidence {
	return evidencedto.Evidence{
		Subtype:     "coverage",
		Source:      "test",
		CollectedAt: time.Now().UTC(),
		Coverage: &evidencedto.Coverage{
			TotalLines:   totalLines,
			CoveredLines: coveredLines,
		},
	}
}

var errNotFound = errors.New("not found")

type fakeCaseFileRepo struct {
	mu    sync.Mutex
	store map[string]casefileagg.CaseFile
}

func newFakeCaseFileRepo() *fakeCaseFileRepo {
	return &fakeCaseFileRepo{
		store: make(map[string]casefileagg.CaseFile),
	}
}

func (r *fakeCaseFileRepo) Save(_ context.Context, cf casefileagg.CaseFile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.store[cf.ID().String()] = cf
	return nil
}

func (r *fakeCaseFileRepo) DeleteAbandonedRuns(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ casefilevo.AbandonmentDeadline) error {
	return nil
}

func (r *fakeCaseFileRepo) CommitSeenAt(_ context.Context, _ tenant.TenantID, _ projectvo.ProjectID, _ casefilevo.CommitSHA, _ casefilevo.Branch) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func (r *fakeCaseFileRepo) ReplaceEarlierRuns(_ context.Context, _ casefileagg.CaseFile) error {
	return nil
}

func (r *fakeCaseFileRepo) FindByID(_ context.Context, _ tenant.TenantID, id casefilevo.CaseFileID) (casefileagg.CaseFile, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cf, ok := r.store[id.String()]
	if !ok {
		return casefileagg.CaseFile{}, errNotFound
	}
	return cf, nil
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
}
