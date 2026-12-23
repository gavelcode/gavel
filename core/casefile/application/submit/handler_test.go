package submit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/classify"
	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/judge"
	"github.com/usegavel/gavel/core/casefile/application/submit"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	"github.com/usegavel/gavel/core/project/domain/aggregates"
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
		[]string{"fp-new", "fp-existing"},
		nil,
		evidencedto.ViolationsDelta{},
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

func TestExecuteUpdatesBaselineOnPass(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd := mustCommand(t, project.ID().String(), "abc123", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-1")},
		[]string{"fp-1"},
		[]string{"arch-1"},
		evidencedto.ViolationsDelta{},
		false,
	)

	result, err := handler.Execute(context.Background(), cmd)
	require.NoError(t, err)
	assert.Equal(t, "pass", result.Verdict.Outcome)

	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	assert.False(t, baseline.Standing().IsEmpty())
	assert.Equal(t, []string{"fp-1"}, baseline.Standing().Fingerprints())
}

func TestExecuteSeedsBaselineWithFileCoverage(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd, err := submit.NewCommand(testTenant.String(), project.ID().String(), "abc123", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-1")},
		[]string{"fp-1"}, nil, evidencedto.ViolationsDelta{},
		[]evidencedto.FileCoverage{{FilePath: "file.go", Covered: []int{1, 2}, Uncovered: []int{3}}},
		false, false, time.Now().UTC())
	require.NoError(t, err)

	_, err = handler.Execute(context.Background(), cmd)
	require.NoError(t, err)

	baseline := casefiletest.LoadBaseline(t, baselines, testTenant, project.ID(), "main")
	entries := baseline.Standing().Coverage().Files()
	require.Len(t, entries, 1)
	assert.Equal(t, "file.go", entries[0].Path())
	assert.Equal(t, []int{1, 2}, entries[0].Covered())
	assert.Equal(t, []int{3}, entries[0].Uncovered())
}

func TestExecuteInvalidCommandRejected(t *testing.T) {
	_, err := submit.NewCommand("", "", "sha", "main", nil, nil, nil, evidencedto.ViolationsDelta{}, nil, false, false, time.Now())
	assert.ErrorIs(t, err, submit.ErrInvalidCommand)
}

func TestExecuteCreateCaseFileCommandError(t *testing.T) {
	cfRepo := newFakeCaseFileRepo()
	projRepo := projectmemory.NewProjectRepository()
	baselines := casefiletest.NewBaselines()

	project := mustProject(t)
	seedProject(t, projRepo, project)

	handler := newSubmitHandler(cfRepo, projRepo, baselines)

	cmd, err := submit.NewCommand(testTenant.String(), project.ID().String(), "abc", "main",
		[]evidencedto.Evidence{findingsEvidence("fp-1")},
		[]string{"fp-1"}, nil, evidencedto.ViolationsDelta{}, nil, false, false, time.Time{})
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
		[]string{"fp-1"},
		nil,
		evidencedto.ViolationsDelta{},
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
		nil,
		nil,
		evidencedto.ViolationsDelta{},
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
		nil,
		nil,
		evidencedto.ViolationsDelta{},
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
		[]string{"fp-1"},
		nil,
		evidencedto.ViolationsDelta{},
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
	classifyH := classify.NewHandler(baselines)
	judgeH := judge.NewHandler(cfRepo, judgingPolicies(projRepo))
	finalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, classifyH, judgeH, nil)
	createH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo))
	ingestH := ingestevidence.NewHandler(cfRepo)

	assert.Panics(t, func() { submit.NewHandler(nil, ingestH, finalizeH) })
	assert.Panics(t, func() { submit.NewHandler(createH, nil, finalizeH) })
	assert.Panics(t, func() { submit.NewHandler(createH, ingestH, nil) })
}

func newSubmitHandler(cfRepo *fakeCaseFileRepo, projRepo *projectmemory.ProjectRepository, baselines *casefiletest.Baselines) *submit.Handler {
	classifyH := classify.NewHandler(baselines)
	judgeH := judge.NewHandler(cfRepo, judgingPolicies(projRepo))
	finalizeH := finalize.NewHandler(cfRepo, judgingPolicies(projRepo), baselines, classifyH, judgeH, nil)
	createH := createcasefile.NewHandler(cfRepo, judgingPolicies(projRepo))
	ingestH := ingestevidence.NewHandler(cfRepo)
	return submit.NewHandler(createH, ingestH, finalizeH)
}

func seedProject(t *testing.T, repo *projectmemory.ProjectRepository, project aggregates.Project) {
	t.Helper()
	require.NoError(t, repo.Save(context.Background(), project))
}

func mustProject(t *testing.T) aggregates.Project {
	t.Helper()
	p, err := aggregates.NewProject(testTenant, projecttest.Key(t, "test"), projecttest.Name(t, "test"), projecttest.TargetPattern(t, "//test/..."))
	require.NoError(t, err)
	return p
}

func mustCommand(t *testing.T, projectID, commitSHA, branch string, evidences []evidencedto.Evidence, fps, archIDs []string, archDelta evidencedto.ViolationsDelta, quick bool) submit.Command {
	t.Helper()
	cmd, err := submit.NewCommand(testTenant.String(), projectID, commitSHA, branch, evidences, fps, archIDs, archDelta, nil, quick, false, time.Now().UTC())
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
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projects))
}
