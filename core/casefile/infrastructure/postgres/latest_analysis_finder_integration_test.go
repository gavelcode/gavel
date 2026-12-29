package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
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

func severityEvidence(t *testing.T, severities ...finding.Severity) casefileagg.Evidence {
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
	collected, err := casefileagg.NewEvidence(evidence.SubtypeCodeQuality, casefiletest.Source(t, "pmd"), content, time.Now().UTC())
	require.NoError(t, err)
	return collected
}

func following(t *testing.T, branch string, ids ...projectvo.ProjectID) []latestanalyses.ProjectBranch {
	t.Helper()
	followed := make([]latestanalyses.ProjectBranch, 0, len(ids))
	for _, id := range ids {
		followed = append(followed, latestanalyses.NewProjectBranch(id, casefiletest.Branch(t, branch)))
	}
	return followed
}

func saveAnalysis(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, sha string, startedAt time.Time, judged bool, severities ...finding.Severity) string {
	t.Helper()
	return saveAnalysisOn(t, testDB, project, "main", sha, startedAt, judged, severities...)
}

func saveAnalysisOn(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, branch, sha string, startedAt time.Time, judged bool, severities ...finding.Severity) string {
	t.Helper()
	return saveRun(t, testDB, project, branch, sha, startedAt, judged, true, severities...)
}

func saveRunNobodyLookedAt(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, sha string, startedAt time.Time) string {
	t.Helper()
	return saveRun(t, testDB, project, "main", sha, startedAt, true, false)
}

func saveRun(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, branch, sha string, startedAt time.Time, judged, looked bool, severities ...finding.Severity) string {
	t.Helper()
	repo := casefilepostgres.NewRepository(testDB)
	caseFile := newCaseFileAt(t, project.ID(), sha, branch, startedAt)
	if looked {
		require.NoError(t, caseFile.AddEvidence(severityEvidence(t, severities...), time.Now().UTC()))
	} else {
		require.NoError(t, caseFile.AddEvidence(newCoverageEvidence(t), time.Now().UTC()))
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

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", alpha.ID(), beta.ID(), gamma.ID()))

	require.NoError(t, err)
	require.Len(t, analyses, 2, "a project without case files has no entry")
	assert.Equal(t, "fail", analyses[alpha.ID().String()].Verdict)
	assert.Equal(t, 4, *analyses[alpha.ID().String()].TotalFindings)
	assert.Equal(t, map[string]int{"error": 1, "warning": 2, "note": 1}, analyses[alpha.ID().String()].SeverityCounts)
	assert.Equal(t, 2, *analyses[beta.ID().String()].TotalFindings)
	assert.Equal(t, map[string]int{"note": 2}, analyses[beta.ID().String()].SeverityCounts)
	assert.NotContains(t, analyses, gamma.ID().String())
}

func TestLatestAnalysisFinderIgnoresANewerRunThatIsNotJudgedYet(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "pending")
	saveAnalysis(t, testDB, project, "judged", analysisEpoch, true, finding.SeverityError)
	saveAnalysis(t, testDB, project, "pending", analysisEpoch.Add(time.Hour), false)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))

	require.NoError(t, err)
	analysis, found := analyses[project.ID().String()]
	require.True(t, found)
	assert.Equal(t, "fail", analysis.Verdict)
	assert.Equal(t, 1, *analysis.TotalFindings)
	assert.Equal(t, map[string]int{"error": 1}, analysis.SeverityCounts)
}

func TestLatestAnalysisFinderAnswersNothingForAProjectWithoutAJudgedRun(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "open")
	saveAnalysis(t, testDB, project, "pending", analysisEpoch, false)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))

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

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))

	require.NoError(t, err)
	analysis := analyses[project.ID().String()]
	assert.Equal(t, 1, *analysis.TotalFindings)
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
	if second > first {
		winner = second
	}
	wantedFindings := map[string]int{first: 1, second: 2}[winner]

	for range 3 {
		analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))
		require.NoError(t, err)
		assert.Equal(t, wantedFindings, *analyses[project.ID().String()].TotalFindings, "the greatest id wins a full tie, every time")
	}

	_, err = testDB.ExecContext(context.Background(), "UPDATE casefiles SET created_at = '2026-03-01T11:00:00Z' WHERE id = ?", second)
	require.NoError(t, err)
	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))
	require.NoError(t, err)
	assert.Equal(t, 2, *analyses[project.ID().String()].TotalFindings, "the later created wins before the id is looked at")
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

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", mine.ID(), theirs.ID()))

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

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))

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

	_, err := finder.LatestAnalyses(ctx, testTenantID, following(t, "main", projectvo.NewProjectID(uuid.New())))

	assert.Error(t, err)
}

func TestLatestAnalysisFinderAnswersOnlyForTheBranchItWasAskedFor(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "branches")
	saveAnalysisOn(t, testDB, project, "main", "on-main", analysisEpoch, true, finding.SeverityNote)
	saveAnalysisOn(t, testDB, project, "feature/x", "on-pull-request", analysisEpoch.Add(time.Hour), true, finding.SeverityError, finding.SeverityError)

	onMain, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))
	require.NoError(t, err)
	onFeature, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "feature/x", project.ID()))
	require.NoError(t, err)

	assert.Equal(t, 1, *onMain[project.ID().String()].TotalFindings)
	assert.Equal(t, 2, *onFeature[project.ID().String()].TotalFindings)
}

func TestLatestAnalysisFinderAnswersNothingForABranchThatWasNeverAnalysed(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "other-branch")
	saveAnalysisOn(t, testDB, project, "feature/x", "only-pull-request", analysisEpoch, true, finding.SeverityError)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))

	require.NoError(t, err)
	assert.NotContains(t, analyses, project.ID().String())
}

func TestLatestAnalysisFinderFollowsADifferentBranchForEachProject(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	alpha := insertProjectNamed(t, testDB, testTenantID, "alpha")
	beta := insertProjectNamed(t, testDB, testTenantID, "beta")
	saveAnalysisOn(t, testDB, alpha, "main", "a-main", analysisEpoch, true, finding.SeverityNote)
	saveAnalysisOn(t, testDB, alpha, "trunk", "a-trunk", analysisEpoch.Add(time.Hour), true, finding.SeverityError)
	saveAnalysisOn(t, testDB, beta, "main", "b-main", analysisEpoch, true, finding.SeverityError)
	saveAnalysisOn(t, testDB, beta, "trunk", "b-trunk", analysisEpoch.Add(time.Hour), true, finding.SeverityNote)
	followed := append(following(t, "main", alpha.ID()), following(t, "trunk", beta.ID())...)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, followed)

	require.NoError(t, err)
	assert.Equal(t, 1, *analyses[alpha.ID().String()].TotalFindings)
	assert.Equal(t, 1, *analyses[beta.ID().String()].TotalFindings)
	assert.Equal(t, map[string]int{"note": 1}, analyses[alpha.ID().String()].SeverityCounts)
	assert.Equal(t, map[string]int{"note": 1}, analyses[beta.ID().String()].SeverityCounts)
}

func TestLatestAnalysisFinderDoesNotAnswerZeroFindingsWhenNobodyLooked(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "unlooked")
	saveRunNobodyLookedAt(t, testDB, project, "coverage-only", analysisEpoch)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))

	require.NoError(t, err)
	analysis, found := analyses[project.ID().String()]
	require.True(t, found)
	assert.Equal(t, "fail", analysis.Verdict)
	assert.Nil(t, analysis.TotalFindings)
	assert.Empty(t, analysis.SeverityCounts)
}

func TestLatestAnalysisFinderAnswersZeroWhenSomebodyLookedAndFoundNothing(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "clean")
	saveAnalysis(t, testDB, project, "clean", analysisEpoch, true)

	analyses, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))

	require.NoError(t, err)
	analysis := analyses[project.ID().String()]
	require.NotNil(t, analysis.TotalFindings)
	assert.Zero(t, *analysis.TotalFindings)
}

func TestLatestAnalysisShowsTheFormerBranchUntilTheNewOneHasARun(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	analysedAt := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	saveAnalysisOn(t, testDB, project, "master", "old", analysedAt, true, severities(9)...)
	renamed := []latestanalyses.ProjectBranch{latestanalyses.NewProjectBranch(project.ID(), casefiletest.Branch(t, "main")).WithFormer([]casefilevo.Branch{casefiletest.Branch(t, "master")})}

	before, err := finder.LatestAnalyses(context.Background(), testTenantID, renamed)
	require.NoError(t, err)
	saveAnalysisOn(t, testDB, project, "main", "new", analysedAt.Add(24*time.Hour), true, severities(2)...)
	saveAnalysisOn(t, testDB, project, "master", "stale", analysedAt.Add(48*time.Hour), true, severities(30)...)
	after, err := finder.LatestAnalyses(context.Background(), testTenantID, renamed)
	require.NoError(t, err)

	require.Contains(t, before, project.ID().String())
	assert.Equal(t, 9, *before[project.ID().String()].TotalFindings)
	assert.Equal(t, "master", before[project.ID().String()].Branch)
	assert.True(t, before[project.ID().String()].StandsIn)
	assert.Equal(t, 2, *after[project.ID().String()].TotalFindings)
	assert.Equal(t, "main", after[project.ID().String()].Branch)
	assert.False(t, after[project.ID().String()].StandsIn)
}
