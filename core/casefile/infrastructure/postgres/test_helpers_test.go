package postgres_test

import (
	"context"
	"fmt"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/projecttest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/architecture"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/coverage"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/toolexecution"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	"github.com/usegavel/gavel/core/platform/infrastructure/database/testkit"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	"github.com/usegavel/gavel/core/project/domain/valueobjects/language"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
)

var testTenantID = tenant.NewTenantID(uuid.MustParse("22222222-2222-2222-2222-222222222222"))

func setupDB(t *testing.T) *dbpkg.DB {
	testDB := testkit.TestDB(t)
	seedTenant(t, testDB)
	return testDB
}

func seedTenant(t *testing.T, testDB *dbpkg.DB) {
	t.Helper()
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		testTenantID.UUID(), "test-tenant", "Test Tenant", "active", dbpkg.Now())
	require.NoError(t, err)
}

func mustGenerateProjectID(t *testing.T) projectvo.ProjectID {
	t.Helper()
	id, err := projectvo.ParseProjectID(uuid.NewString())
	require.NoError(t, err)
	return id
}

func insertTestProject(t *testing.T, db *dbpkg.DB) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(testTenantID, projecttest.Key(t, "test-project"), projecttest.Name(t, "Test Project"), projecttest.TargetPattern(t, "//test/..."))
	require.NoError(t, err)
	repo := projectpostgres.NewRepository(db)
	require.NoError(t, repo.Save(context.Background(), project))
	return project
}

func newTestCaseFile(t *testing.T, projectID projectvo.ProjectID, commitSHA, branch string) casefileagg.CaseFile {
	t.Helper()
	return newCaseFileAt(t, projectID, commitSHA, branch, time.Now().UTC())
}

func newCaseFileAt(t *testing.T, projectID projectvo.ProjectID, commitSHA, branch string, startedAt time.Time) casefileagg.CaseFile {
	t.Helper()
	commitSHA1, err := casefilevo.NewCommitSHA(commitSHA)
	require.NoError(t, err)
	branch1, err := casefilevo.NewBranch(branch)
	require.NoError(t, err)
	caseFile, err := casefileagg.NewCaseFile(testTenantID, projectID, commitSHA1, branch1, startedAt, startedAt)
	require.NoError(t, err)
	return caseFile
}

func newFindingsEvidence(t *testing.T) evidence.Evidence {
	t.Helper()
	fp1, err := finding.NewFingerprintID("fp-aaa")
	require.NoError(t, err)
	fp2, err := finding.NewFingerprintID("fp-bbb")
	require.NoError(t, err)

	f1, err := finding.NewFinding("pmd", "UnusedVariable", finding.SeverityWarning, "src/Foo.java", 10, "unused var x", fp1)
	require.NoError(t, err)
	f2, err := finding.NewFinding("spotbugs", "NP_NULL_DEREF", finding.SeverityError, "src/Bar.java", 25, "null deref", fp2)
	require.NoError(t, err)

	fc, err := finding.NewContent(evidence.SubtypeCodeQuality, []finding.Finding{f1, f2})
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeCodeQuality, "pmd", fc, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func newCoverageEvidence(t *testing.T) evidence.Evidence {
	t.Helper()
	lang, err := language.NewLanguage("java")
	require.NoError(t, err)
	lc, err := coverage.NewLanguageStats(lang, 100, 80)
	require.NoError(t, err)
	cc, err := coverage.NewContent(100, 80, []coverage.LanguageStats{lc})
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeCoverage, "jacoco", cc, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func newArchitectureEvidence(t *testing.T) evidence.Evidence {
	t.Helper()
	v1, err := architecture.NewViolation("no-domain-to-infra", "domain.user", "infra.db", "domain imports infrastructure")
	require.NoError(t, err)
	v2, err := architecture.NewViolation("no-circular-deps", "pkg.a", "pkg.b", "circular dependency")
	require.NoError(t, err)
	ac, err := architecture.NewContent([]architecture.Violation{v1, v2})
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeArchitecture, "archtest", ac, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func newNewCodeCoverageEvidence(t *testing.T) evidence.Evidence {
	t.Helper()
	ncc, err := coverage.NewPatchContent(45, 50)
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeNewCodeCoverage, "diff-cover", ncc, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func newToolExecutionEvidence(t *testing.T) evidence.Evidence {
	t.Helper()
	f1, err := toolexecution.NewFailure("pmd", "exit code 1: analyzer crashed")
	require.NoError(t, err)
	f2, err := toolexecution.NewFailure("spotbugs", "timed out after 300s")
	require.NoError(t, err)
	tec, err := toolexecution.NewContent([]toolexecution.Failure{f1, f2})
	require.NoError(t, err)
	ev, err := evidence.NewEvidence(evidence.SubtypeToolExecution, "sarif", tec, time.Now().UTC())
	require.NoError(t, err)
	return ev
}

func insertGavelspaceProject(t *testing.T, database *dbpkg.DB, gavelspaceName, projectID string) {
	t.Helper()
	ctx := context.Background()
	_, err := database.ExecContext(ctx,
		"INSERT INTO gavelspaces (name, tenant_id) VALUES (?, ?) ON CONFLICT DO NOTHING",
		gavelspaceName, testTenantID.UUID())
	require.NoError(t, err)
	_, err = database.ExecContext(ctx,
		"INSERT INTO gavelspace_projects (gavelspace_name, project_id, tenant_id) VALUES (?, ?, ?)",
		gavelspaceName, projectID, testTenantID.UUID())
	require.NoError(t, err)
}

func newTestVerdict(t *testing.T) verdict.Result {
	t.Helper()
	r1 := verdict.NewRuling(evidence.SubtypeCodeQuality, true, "0 errors found")
	r2 := verdict.NewRuling(evidence.SubtypeCoverage, false, "coverage 80% < 90%")
	verdictRes, err := verdict.Compose([]verdict.Ruling{r1, r2}, time.Now().UTC())
	require.NoError(t, err)
	return verdictRes
}

func judgedCaseFile(t *testing.T, repo *casefilepostgres.Repository, caseFile casefileagg.CaseFile, judgment verdict.Result) (casefileagg.CaseFile, error) {
	t.Helper()
	require.NoError(t, repo.Save(context.Background(), caseFile))
	reconstituted, err := casefileagg.ReconstituteCaseFile(
		caseFile.ID(), testTenantID, caseFile.ProjectID(), caseFile.CommitSHA(), caseFile.Branch(),
		caseFile.StartedAt(), caseFile.Evidences(), &judgment, false, 1,
	)
	if err != nil {
		return casefileagg.CaseFile{}, fmt.Errorf("reconstitute case file: %w", err)
	}
	return reconstituted, nil
}
