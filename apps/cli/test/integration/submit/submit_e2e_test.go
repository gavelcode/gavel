package submit_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/createcasefile"
	"github.com/usegavel/gavel/core/casefile/application/evidencedto"
	"github.com/usegavel/gavel/core/casefile/application/finalize"
	"github.com/usegavel/gavel/core/casefile/application/ingestevidence"
	"github.com/usegavel/gavel/core/casefile/application/recordbaseline"
	casefilememory "github.com/usegavel/gavel/core/casefile/infrastructure/memory"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/casefile/infrastructure/projectpolicy"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	"github.com/usegavel/gavel/core/project/application/getpolicy"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectrepo "github.com/usegavel/gavel/core/project/domain/repositories"
	projectmemory "github.com/usegavel/gavel/core/project/infrastructure/memory"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

func TestSubmitFlow_HappyPathProducesVerdict(t *testing.T) {
	ctx := context.Background()
	testDB := testkit.TestDB(t)
	seedLocalTenant(ctx, t, testDB)

	projectRepo := projectpostgres.NewRepository(testDB)
	caseFileRepo := casefilepostgres.NewRepository(testDB)

	createH := createcasefile.NewHandler(caseFileRepo, judgingPolicies(projectRepo), casefilememory.LocalRegistry{})
	ingestH := ingestevidence.NewHandler(caseFileRepo, ingestevidence.DiscardedFileCoverage{})
	baselines := casefilepostgres.NewBaselineRepository(testDB)
	finalizeH := finalize.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines, recordbaseline.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines))

	project := seedProject(ctx, t, projectRepo, "dogfood")

	createCmd, err := createcasefile.NewCommand(tenant.LocalTenantID.String(), project.ID().String(), "abc123", "main", time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	createRes, err := createH.Execute(ctx, createCmd)
	require.NoError(t, err)
	require.NotEmpty(t, createRes.CaseFileID, "createcasefile must return a case_file_id")

	ingestCmd, err := ingestevidence.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID, []evidencedto.Evidence{cleanFinding(t)})
	require.NoError(t, err)
	ingestRes, err := ingestH.Execute(ctx, ingestCmd)
	require.NoError(t, err)
	require.Len(t, ingestRes.EvidenceIDs, 1, "ingestevidence must return one id per evidence")

	finalizeCmd, err := finalize.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID, finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)
	finalizeRes, err := finalizeH.Execute(ctx, finalizeCmd)
	require.NoError(t, err, "finalize must succeed when classify + judge have everything they need")

	assert.Equal(t, createRes.CaseFileID, finalizeRes.CaseFileID)
	assert.Equal(t, "pass", finalizeRes.Verdict.Outcome, "a clean finding set with no quality-gate violations must pass")
	assert.Equal(t, 1, finalizeRes.Counters.FindingsCount, "the counters must reflect the single finding ingested")
	assert.True(t, finalizeRes.Counters.HasTracking, "classify always runs unless fresh_evaluation=true")
}

func TestSubmitFlow_FreshEvaluationSkipsClassify(t *testing.T) {
	ctx := context.Background()
	testDB := testkit.TestDB(t)
	seedLocalTenant(ctx, t, testDB)
	projectRepo := projectpostgres.NewRepository(testDB)
	caseFileRepo := casefilepostgres.NewRepository(testDB)
	createH := createcasefile.NewHandler(caseFileRepo, judgingPolicies(projectRepo), casefilememory.LocalRegistry{})
	ingestH := ingestevidence.NewHandler(caseFileRepo, ingestevidence.DiscardedFileCoverage{})
	baselines := casefilepostgres.NewBaselineRepository(testDB)
	finalizeH := finalize.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines, recordbaseline.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines))

	project := seedProject(ctx, t, projectRepo, "fresh-dogfood")

	createCmd, err := createcasefile.NewCommand(
		tenant.LocalTenantID.String(),
		project.ID().String(),
		"abc123", "main",
		time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		createcasefile.WithAbsolute(),
	)
	require.NoError(t, err)
	createRes, err := createH.Execute(ctx, createCmd)
	require.NoError(t, err)

	ingestCmd, err := ingestevidence.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID, []evidencedto.Evidence{cleanFinding(t)})
	require.NoError(t, err)
	_, err = ingestH.Execute(ctx, ingestCmd)
	require.NoError(t, err)

	finalizeCmd, err := finalize.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID, finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)
	finalizeRes, err := finalizeH.Execute(ctx, finalizeCmd)
	require.NoError(t, err)

	assert.False(t, finalizeRes.Counters.HasTracking, "fresh_evaluation=true must skip classify")
	assert.Equal(t, "pass", finalizeRes.Verdict.Outcome)
}

func TestSubmitFlow_FinalizingAgainAnswersTheStoredVerdict(t *testing.T) {
	ctx := context.Background()
	testDB := testkit.TestDB(t)
	seedLocalTenant(ctx, t, testDB)
	projectRepo := projectpostgres.NewRepository(testDB)
	caseFileRepo := casefilepostgres.NewRepository(testDB)
	createH := createcasefile.NewHandler(caseFileRepo, judgingPolicies(projectRepo), casefilememory.LocalRegistry{})
	ingestH := ingestevidence.NewHandler(caseFileRepo, ingestevidence.DiscardedFileCoverage{})
	baselines := casefilepostgres.NewBaselineRepository(testDB)
	finalizeH := finalize.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines, recordbaseline.NewHandler(caseFileRepo, judgingPolicies(projectRepo), baselines))

	project := seedProject(ctx, t, projectRepo, "double-finalize")
	createCmd, err := createcasefile.NewCommand(tenant.LocalTenantID.String(), project.ID().String(), "abc123", "main", time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	createRes, err := createH.Execute(ctx, createCmd)
	require.NoError(t, err)

	ingestCmd, err := ingestevidence.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID, []evidencedto.Evidence{cleanFinding(t)})
	require.NoError(t, err)
	_, err = ingestH.Execute(ctx, ingestCmd)
	require.NoError(t, err)

	finalizeCmd, err := finalize.NewCommand(tenant.LocalTenantID.String(), createRes.CaseFileID, finalize.Reported{Tests: "not_run"})
	require.NoError(t, err)
	first, err := finalizeH.Execute(ctx, finalizeCmd)
	require.NoError(t, err)

	again, err := finalizeH.Execute(ctx, finalizeCmd)
	require.NoError(t, err)
	require.NoError(t, again.BaselineFailure)
	assert.Equal(t, first.Verdict.Outcome, again.Verdict.Outcome)
	assert.Equal(t, first.Verdict.Rulings, again.Verdict.Rulings)
	assert.WithinDuration(t, first.Verdict.EvaluatedAt, again.Verdict.EvaluatedAt, time.Second)
	assert.Equal(t, first.Counters, again.Counters)
}

func seedLocalTenant(ctx context.Context, t *testing.T, db *database.DB) {
	t.Helper()
	_, err := db.ExecContext(ctx,
		"INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, NOW()) ON CONFLICT DO NOTHING",
		tenant.LocalTenantID.UUID(), "local", "Local", "active")
	require.NoError(t, err)
}

func seedProject(ctx context.Context, t *testing.T, repo *projectpostgres.Repository, key string) projectagg.Project {
	t.Helper()
	p, err := projectagg.NewProject(tenant.LocalTenantID, projecttest.Key(t, key), projecttest.Name(t, "Dogfood "+key), projecttest.TargetPattern(t, "//..."), projecttest.Moment)
	require.NoError(t, err)
	p.ClearEvents()
	require.NoError(t, repo.Save(ctx, p))
	return p
}

func cleanFinding(t *testing.T) evidencedto.Evidence {
	t.Helper()
	return evidencedto.Evidence{
		Subtype:     "code_quality",
		Source:      "golangci-lint",
		CollectedAt: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		Findings: []evidencedto.Finding{{
			Tool:          "golangci-lint",
			RuleID:        "errcheck",
			Severity:      "note",
			FilePath:      "main.go",
			Line:          1,
			Message:       "ignored error",
			FingerprintID: "11111111-1111-1111-1111-111111111111",
		}},
	}
}

func judgingPolicies(projects projectrepo.ProjectRepository) *projectpolicy.Translator {
	return projectpolicy.NewTranslator(getpolicy.NewHandler(projectmemory.NewPolicyFinder(projects)))
}
