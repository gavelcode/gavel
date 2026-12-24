package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/iam/domain/valueobjects/tenant"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
	projectpostgres "github.com/usegavel/gavel/core/project/infrastructure/postgres"
	"github.com/usegavel/gavel/core/project/projecttest"
)

var analysisEpoch = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func insertProjectNamed(t *testing.T, testDB *dbpkg.DB, owner tenant.TenantID, key string) projectagg.Project {
	t.Helper()
	project, err := projectagg.NewProject(owner, projecttest.Key(t, key), projecttest.Name(t, key), projecttest.TargetPattern(t, "//"+key+"/..."), projecttest.Moment)
	require.NoError(t, err)
	require.NoError(t, projectpostgres.NewRepository(testDB).Save(context.Background(), project))
	return project
}

func severityEvidence(t *testing.T, severities ...finding.Severity) evidence.Evidence {
	t.Helper()
	findings := make([]finding.Finding, 0, len(severities))
	for index, severity := range severities {
		fingerprint, err := finding.NewFingerprintID("fp-" + uuid.NewString())
		require.NoError(t, err)
		item, err := finding.NewFinding("pmd", "Rule"+string(rune('A'+index)), severity, "src/File.java", index+1, "message", fingerprint)
		require.NoError(t, err)
		findings = append(findings, item)
	}
	content, err := finding.NewContent(evidence.SubtypeCodeQuality, findings)
	require.NoError(t, err)
	collected, err := evidence.NewEvidence(evidence.SubtypeCodeQuality, "pmd", content, time.Now().UTC())
	require.NoError(t, err)
	return collected
}

func saveAnalysis(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, sha string, startedAt time.Time, judged bool, severities ...finding.Severity) string {
	t.Helper()
	repo := casefilepostgres.NewRepository(testDB)
	caseFile := newCaseFileAt(t, project.ID(), sha, "main", startedAt)
	if len(severities) > 0 {
		require.NoError(t, caseFile.AddEvidence(severityEvidence(t, severities...), time.Now().UTC()))
	}
	if judged {
		caseFile, err := judgedCaseFile(t, repo, caseFile, newTestVerdict(t))
		require.NoError(t, err)
		require.NoError(t, repo.Save(context.Background(), caseFile))
		return caseFile.ID().String()
	}
	require.NoError(t, repo.Save(context.Background(), caseFile))
	return caseFile.ID().String()
}

func TestLatestAnalysisFinderAnswersEveryProjectWithItsLatestCaseFile(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	alpha := insertProjectNamed(t, testDB, testTenantID, "alpha")
	beta := insertProjectNamed(t, testDB, testTenantID, "beta")
	gamma := insertProjectNamed(t, testDB, testTenantID, "gamma")

	saveAnalysis(t, testDB, alpha, "a-old", analysisEpoch, true, finding.SeverityError, finding.SeverityError, finding.SeverityError)
	saveAnalysis(t, testDB, alpha, "a-new", analysisEpoch.Add(time.Hour), true, finding.SeverityError, finding.SeverityWarning, finding.SeverityWarning, finding.SeverityNote)
	saveAnalysis(t, testDB, alpha, "a-mid", analysisEpoch.Add(30*time.Minute), true, finding.SeverityNote)
	saveAnalysis(t, testDB, beta, "b-old", analysisEpoch.Add(2*time.Hour), true, finding.SeverityWarning)
	saveAnalysis(t, testDB, beta, "b-new", analysisEpoch.Add(3*time.Hour), true, finding.SeverityNote, finding.SeverityNote)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, []projectvo.ProjectID{alpha.ID(), beta.ID(), gamma.ID()})

	require.NoError(t, err)
	require.Len(t, analyses, 2, "a project without case files has no entry")
	assert.Equal(t, "fail", analyses[alpha.ID().String()].Verdict)
	assert.Equal(t, 4, analyses[alpha.ID().String()].TotalFindings)
	assert.Equal(t, map[string]int{"error": 1, "warning": 2, "note": 1}, analyses[alpha.ID().String()].SeverityCounts)
	assert.Equal(t, 2, analyses[beta.ID().String()].TotalFindings)
	assert.Equal(t, map[string]int{"note": 2}, analyses[beta.ID().String()].SeverityCounts)
	assert.NotContains(t, analyses, gamma.ID().String())
}

func TestLatestAnalysisFinderIgnoresANewerRunThatIsNotJudgedYet(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "pending")
	saveAnalysis(t, testDB, project, "judged", analysisEpoch, true, finding.SeverityError)
	saveAnalysis(t, testDB, project, "pending", analysisEpoch.Add(time.Hour), false)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, []projectvo.ProjectID{project.ID()})

	require.NoError(t, err)
	analysis, found := analyses[project.ID().String()]
	require.True(t, found)
	assert.Equal(t, "fail", analysis.Verdict)
	assert.Equal(t, 1, analysis.TotalFindings)
	assert.Equal(t, map[string]int{"error": 1}, analysis.SeverityCounts)
}

func TestLatestAnalysisFinderAnswersNothingForAProjectWithoutAJudgedRun(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "open")
	saveAnalysis(t, testDB, project, "pending", analysisEpoch, false)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, []projectvo.ProjectID{project.ID()})

	require.NoError(t, err)
	assert.NotContains(t, analyses, project.ID().String())
}

func TestLatestAnalysisFinderCountsAFindingReportedTwiceOnce(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "twice")
	caseFile := newCaseFileAt(t, project.ID(), "twice", "main", analysisEpoch)
	require.NoError(t, caseFile.AddEvidence(repeatedFindingEvidence(t, "pmd", "fp-same"), time.Now().UTC()))
	require.NoError(t, caseFile.AddEvidence(repeatedFindingEvidence(t, "checkstyle", "fp-same"), time.Now().UTC()))
	saveJudgedRun(t, testDB, caseFile)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, []projectvo.ProjectID{project.ID()})

	require.NoError(t, err)
	analysis := analyses[project.ID().String()]
	assert.Equal(t, 1, analysis.TotalFindings)
	assert.Equal(t, map[string]int{"warning": 1}, analysis.SeverityCounts)
}

func TestLatestAnalysisFinderBreaksATieOnStartedAtByCreationThenId(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "tie")
	first := saveAnalysis(t, testDB, project, "tie-1", analysisEpoch, true, finding.SeverityError)
	second := saveAnalysis(t, testDB, project, "tie-2", analysisEpoch, true, finding.SeverityNote, finding.SeverityNote)
	_, err := testDB.ExecContext(context.Background(), "UPDATE casefiles SET created_at = '2026-03-01T10:00:00Z' WHERE project_id = ?", project.ID().UUID())
	require.NoError(t, err)
	winner := first
	if second < first {
		winner = second
	}
	wantedFindings := map[string]int{first: 1, second: 2}[winner]

	for range 3 {
		analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, []projectvo.ProjectID{project.ID()})
		require.NoError(t, err)
		assert.Equal(t, wantedFindings, analyses[project.ID().String()].TotalFindings, "the lowest id wins a full tie, every time")
	}

	_, err = testDB.ExecContext(context.Background(), "UPDATE casefiles SET created_at = '2026-03-01T11:00:00Z' WHERE id = ?", second)
	require.NoError(t, err)
	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, []projectvo.ProjectID{project.ID()})
	require.NoError(t, err)
	assert.Equal(t, 2, analyses[project.ID().String()].TotalFindings, "the later created wins before the id is looked at")
}

func TestLatestAnalysisFinderNeverAnswersForAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	otherTenant := tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenant.UUID(), "other-tenant", "Other Tenant", "active", dbpkg.Now())
	require.NoError(t, err)
	mine := insertProjectNamed(t, testDB, testTenantID, "mine")
	theirs := insertProjectNamed(t, testDB, otherTenant, "theirs")
	saveAnalysis(t, testDB, mine, "mine-1", analysisEpoch, true, finding.SeverityError)
	otherCaseFile := newCaseFileAt(t, theirs.ID(), "theirs-1", "main", analysisEpoch)
	require.NoError(t, casefilepostgres.NewRepository(testDB).Save(context.Background(), otherCaseFile))
	_, err = testDB.ExecContext(context.Background(), "UPDATE casefiles SET tenant_id = ? WHERE id = ?", otherTenant.UUID(), otherCaseFile.ID().UUID())
	require.NoError(t, err)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, []projectvo.ProjectID{mine.ID(), theirs.ID()})

	require.NoError(t, err)
	assert.Contains(t, analyses, mine.ID().String())
	assert.NotContains(t, analyses, theirs.ID().String())
}

func TestLatestAnalysisFinderIgnoresACaseFileOfTheProjectThatBelongsToAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	otherTenant := tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenant.UUID(), "other-tenant", "Other Tenant", "active", dbpkg.Now())
	require.NoError(t, err)
	project := insertProjectNamed(t, testDB, testTenantID, "shared")
	id := saveAnalysis(t, testDB, project, "shared-1", analysisEpoch, true, finding.SeverityError)
	_, err = testDB.ExecContext(context.Background(), "UPDATE casefiles SET tenant_id = ? WHERE id = ?", otherTenant.UUID(), id)
	require.NoError(t, err)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, []projectvo.ProjectID{project.ID()})

	require.NoError(t, err)
	assert.Empty(t, analyses)
}

func TestLatestAnalysisFinderAsksNothingOfAnEmptyList(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, nil)

	require.NoError(t, err)
	assert.Empty(t, analyses)
}

func TestLatestAnalysisFinderReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := finder.LatestAnalyses(ctx, testTenantID, []projectvo.ProjectID{projectvo.NewProjectID(uuid.New())})

	assert.Error(t, err)
}
