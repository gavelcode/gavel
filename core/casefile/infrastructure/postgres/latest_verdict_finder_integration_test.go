package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestverdicts"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/verdict"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func saveJudged(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, sha string, startedAt time.Time, codeQualityPassed bool) string {
	t.Helper()
	repo := casefilepostgres.NewRepository(testDB)
	caseFile := newCaseFileAt(t, project.ID(), sha, "main", startedAt)
	rulings := []verdict.Ruling{
		verdict.NewRuling(evidence.SubtypeCodeQuality, codeQualityPassed, "1 error found (max 0)"),
		verdict.NewRuling(evidence.SubtypeCoverage, true, "85.3% coverage (min 80.0%)"),
	}
	judgment, err := verdict.Compose(rulings, startedAt)
	require.NoError(t, err)
	judged, err := judgedCaseFile(t, repo, caseFile, judgment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))
	return judged.ID().String()
}

func commitOf(t *testing.T, project projectagg.Project, sha string) latestverdicts.ProjectCommit {
	t.Helper()
	return commitOnBranch(t, project, sha, "main")
}

func commitOnBranch(t *testing.T, project projectagg.Project, sha, branch string) latestverdicts.ProjectCommit {
	t.Helper()
	return latestverdicts.ProjectCommit{ProjectID: project.ID(), CommitSHA: sha, Branch: branchNamed(t, branch)}
}

func TestLatestVerdictFinderKeepsApartTheProjectsAnalysedOnTheSameCommit(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	alpha := insertProjectNamed(t, testDB, testTenantID, "alpha")
	beta := insertProjectNamed(t, testDB, testTenantID, "beta")
	saveJudged(t, testDB, alpha, "shared-sha", analysisEpoch, true)
	saveJudged(t, testDB, beta, "shared-sha", analysisEpoch.Add(time.Hour), false)

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID,
		[]latestverdicts.ProjectCommit{commitOf(t, alpha, "shared-sha"), commitOf(t, beta, "shared-sha")}, false)

	require.NoError(t, err)
	require.Len(t, verdicts, 2)
	assert.Equal(t, "pass", verdicts[commitOf(t, alpha, "shared-sha")].Outcome)
	assert.Equal(t, "fail", verdicts[commitOf(t, beta, "shared-sha")].Outcome)
}

func TestLatestVerdictFinderAnswersTheJudgedRunThatStartedLastOnTheCommit(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveJudged(t, testDB, project, "sha-1", analysisEpoch.Add(time.Hour), true)
	saveJudged(t, testDB, project, "sha-1", analysisEpoch, false)

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, false)

	require.NoError(t, err)
	assert.Equal(t, "pass", verdicts[commitOf(t, project, "sha-1")].Outcome, "started_at decides, not the order of creation")
}

func TestLatestVerdictFinderBreaksATieOfStartByCreationAndThenById(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	first := saveJudged(t, testDB, project, "sha-1", analysisEpoch, false)
	second := saveJudged(t, testDB, project, "sha-1", analysisEpoch, true)
	_, err := testDB.ExecContext(context.Background(), "UPDATE casefiles SET created_at = ? WHERE id IN (?, ?)", analysisEpoch, first, second)
	require.NoError(t, err)
	outcomes := map[string]string{first: "fail", second: "pass"}
	greatest := first
	if second > first {
		greatest = second
	}

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, false)

	require.NoError(t, err)
	assert.Equal(t, outcomes[greatest], verdicts[commitOf(t, project, "sha-1")].Outcome)
}

func TestLatestVerdictFinderDoesNotLetARunThatIsOnlyOpenHideTheJudgedOne(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveJudged(t, testDB, project, "sha-1", analysisEpoch, true)
	require.NoError(t, casefilepostgres.NewRepository(testDB).Save(context.Background(), newCaseFileAt(t, project.ID(), "sha-1", "main", analysisEpoch.Add(time.Hour))))

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, true)

	require.NoError(t, err)
	require.Contains(t, verdicts, commitOf(t, project, "sha-1"))
	assert.Equal(t, "pass", verdicts[commitOf(t, project, "sha-1")].Outcome)
	assert.NotEmpty(t, verdicts[commitOf(t, project, "sha-1")].Rulings)
}

func TestLatestVerdictFinderOmitsACommitWhoseRunsAreAllOpen(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	require.NoError(t, casefilepostgres.NewRepository(testDB).Save(context.Background(), newCaseFileAt(t, project.ID(), "sha-1", "main", analysisEpoch)))

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, true)

	require.NoError(t, err)
	assert.Empty(t, verdicts)
}

func TestLatestVerdictFinderOmitsACommitWithoutCaseFile(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveJudged(t, testDB, project, "sha-1", analysisEpoch, true)

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID,
		[]latestverdicts.ProjectCommit{commitOf(t, project, "sha-2"), {ProjectID: projectvo.NewProjectID(uuid.New()), CommitSHA: "sha-1", Branch: branchNamed(t, "main")}}, false)

	require.NoError(t, err)
	assert.Empty(t, verdicts)
}

func TestLatestVerdictFinderNeverAnswersForAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	otherTenant := tenant.NewTenantID(uuid.MustParse("33333333-3333-3333-3333-333333333333"))
	_, err := testDB.ExecContext(context.Background(),
		`INSERT INTO iam_tenants (id, slug, display_name, status, created_at) VALUES (?, ?, ?, ?, ?)`,
		otherTenant.UUID(), "other-tenant", "Other Tenant", "active", dbpkg.Now())
	require.NoError(t, err)
	theirs := insertProjectNamed(t, testDB, otherTenant, "theirs")
	id := saveJudged(t, testDB, theirs, "sha-1", analysisEpoch, true)
	_, err = testDB.ExecContext(context.Background(), "UPDATE casefiles SET tenant_id = ? WHERE id = ?", otherTenant.UUID(), id)
	require.NoError(t, err)

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, theirs, "sha-1")}, true)

	require.NoError(t, err)
	assert.Empty(t, verdicts)
	verdicts, err = finder.LatestVerdicts(context.Background(), otherTenant, []latestverdicts.ProjectCommit{commitOf(t, theirs, "sha-1")}, false)
	require.NoError(t, err)
	assert.Equal(t, "pass", verdicts[commitOf(t, theirs, "sha-1")].Outcome)
}

func TestLatestVerdictFinderLoadsTheRulingsInOrderOnlyWhenAsked(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveJudged(t, testDB, project, "sha-1", analysisEpoch, false)
	commits := []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}

	without, err := finder.LatestVerdicts(context.Background(), testTenantID, commits, false)
	require.NoError(t, err)
	assert.Equal(t, "fail", without[commits[0]].Outcome)
	assert.Empty(t, without[commits[0]].Rulings)

	with, err := finder.LatestVerdicts(context.Background(), testTenantID, commits, true)
	require.NoError(t, err)
	assert.Equal(t, []latestverdicts.Ruling{
		{Subtype: "code_quality", State: "failed", Detail: "1 error found (max 0)"},
		{Subtype: "coverage", State: "passed", Detail: "85.3% coverage (min 80.0%)"},
	}, with[commits[0]].Rulings)
}

func TestLatestVerdictFinderReturnsErrorOnCancelledContext(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := finder.LatestVerdicts(ctx, testTenantID, []latestverdicts.ProjectCommit{{ProjectID: projectvo.NewProjectID(uuid.New()), CommitSHA: "sha", Branch: branchNamed(t, "main")}}, true)

	assert.Error(t, err)
}

func TestLatestVerdictFinderReturnsTheConditionsOfARulingAndNoneForOlderRows(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	repo := casefilepostgres.NewRepository(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	caseFile := newCaseFileAt(t, project.ID(), "sha-1", "main", analysisEpoch)
	judgment, err := verdict.Compose([]verdict.Ruling{
		verdict.NewRuling(evidence.SubtypeCoverage, false, "88.0% coverage (min 90.0%); coverage delta -1.0% (min 0.0%)",
			verdict.AtLeast("coverage", 88, 90, verdict.UnitPercent), verdict.AtLeast("coverage change", -1, 0, verdict.UnitPercent)),
		verdict.NewRuling(evidence.SubtypeTests, false, "tests failed"),
		verdict.NewRuling(evidence.SubtypeCodeQuality, true, ""),
	}, analysisEpoch)
	require.NoError(t, err)
	judged, err := judgedCaseFile(t, repo, caseFile, judgment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))
	_, err = testDB.ExecContext(context.Background(), "UPDATE rulings SET conditions = NULL WHERE casefile_id = ? AND subtype = ?", judged.ID().UUID(), "code_quality")
	require.NoError(t, err)
	commits := []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}

	with, err := finder.LatestVerdicts(context.Background(), testTenantID, commits, true)

	require.NoError(t, err)
	assert.Equal(t, []latestverdicts.Ruling{
		{Subtype: "coverage", State: "failed", Detail: "88.0% coverage (min 90.0%); coverage delta -1.0% (min 0.0%)", Conditions: []latestverdicts.Condition{
			{Name: "coverage", Operator: "at_least", Measured: 88, MeasuredText: "88.0%", Limit: 90, LimitText: "90.0%", Unit: "percent", Passed: false},
			{Name: "coverage change", Operator: "at_least", Measured: -1, MeasuredText: "-1.0%", Limit: 0, LimitText: "0.0%", Unit: "percent", Passed: false},
		}},
		{Subtype: "tests", State: "failed", Detail: "tests failed"},
		{Subtype: "code_quality", State: "passed"},
	}, with[commits[0]].Rulings)

	loaded, err := repo.FindByID(context.Background(), testTenantID, judged.ID())
	require.NoError(t, err)
	loadedVerdict, ok := loaded.Verdict()
	require.True(t, ok)
	require.Len(t, loadedVerdict.Rulings()[0].Conditions(), 2)
	assert.Equal(t, "coverage change", loadedVerdict.Rulings()[0].Conditions()[1].Name())
	assert.Empty(t, loadedVerdict.Rulings()[1].Conditions())
}

func saveJudgedOn(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, sha, branch string, startedAt time.Time, rulings ...verdict.Ruling) string {
	t.Helper()
	repo := casefilepostgres.NewRepository(testDB)
	caseFile := newCaseFileAt(t, project.ID(), sha, branch, startedAt)
	judgment, err := verdict.Compose(rulings, startedAt)
	require.NoError(t, err)
	judged, err := judgedCaseFile(t, repo, caseFile, judgment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))
	return judged.ID().String()
}

func TestLatestVerdictFinderAnswersForTheBranchAskedAndNotForTheSameCommitOnAnother(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	onMain := saveJudgedOn(t, testDB, project, "sha-1", "main", analysisEpoch.Add(time.Hour), verdict.NewRuling(evidence.SubtypeCoverage, true, "ok"))
	onFeature := saveJudgedOn(t, testDB, project, "sha-1", "feature", analysisEpoch, verdict.NewRuling(evidence.SubtypeCoverage, false, "low"))

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID,
		[]latestverdicts.ProjectCommit{commitOnBranch(t, project, "sha-1", "feature"), commitOnBranch(t, project, "sha-1", "other")}, false)

	require.NoError(t, err)
	require.Len(t, verdicts, 1)
	assert.Equal(t, "fail", verdicts[commitOnBranch(t, project, "sha-1", "feature")].Outcome)
	assert.Equal(t, onFeature, verdicts[commitOnBranch(t, project, "sha-1", "feature")].CaseFileID)
	assert.NotEqual(t, onMain, onFeature)
}

func TestLatestVerdictFinderSaysWhichRunItAnsweredAndWhenItStarted(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveJudgedOn(t, testDB, project, "sha-1", "main", analysisEpoch, verdict.NewRuling(evidence.SubtypeCoverage, false, "low"))
	later := saveJudgedOn(t, testDB, project, "sha-1", "main", analysisEpoch.Add(time.Hour), verdict.NewRuling(evidence.SubtypeCoverage, true, "ok"))

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, false)

	require.NoError(t, err)
	assert.Equal(t, later, verdicts[commitOf(t, project, "sha-1")].CaseFileID)
	assert.True(t, analysisEpoch.Add(time.Hour).Equal(verdicts[commitOf(t, project, "sha-1")].StartedAt))
}

func TestLatestVerdictFinderTellsAnUnevaluatedAndAnIncompleteRulingFromAMetOne(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveJudgedOn(t, testDB, project, "sha-1", "main", analysisEpoch,
		verdict.NotEvaluated(evidence.SubtypeCoverage),
		verdict.ReconstituteRuling(evidence.SubtypeToolExecution, verdict.StateIncomplete, "incomplete analysis: 1 of 3 files"),
		verdict.NewRuling(evidence.SubtypeTests, true, "ok"),
		verdict.NewRuling(evidence.SubtypeCodeQuality, false, "1 error"))

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, true)

	require.NoError(t, err)
	states := map[string]string{}
	for _, ruling := range verdicts[commitOf(t, project, "sha-1")].Rulings {
		states[ruling.Subtype] = ruling.State
	}
	assert.Equal(t, map[string]string{"coverage": "not_evaluated", "tool_execution": "incomplete", "tests": "passed", "code_quality": "failed"}, states)
}

func TestLatestVerdictFinderAnswersWhenTheCommitWasFirstSeen(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestVerdictFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveJudged(t, testDB, project, "sha-1", analysisEpoch, true)
	repo := casefilepostgres.NewRepository(testDB)
	rerun := newCaseFileAt(t, project.ID(), "sha-1", "main", analysisEpoch.Add(time.Hour), casefileagg.CommitFirstSeenAt(analysisEpoch))
	judgment, err := verdict.Compose([]verdict.Ruling{verdict.NewRuling(evidence.SubtypeCoverage, true, "85.3% coverage (min 80.0%)")}, analysisEpoch.Add(time.Hour))
	require.NoError(t, err)
	judged, err := judgedCaseFile(t, repo, rerun, judgment)
	require.NoError(t, err)
	require.NoError(t, repo.Save(context.Background(), judged))

	verdicts, err := finder.LatestVerdicts(context.Background(), testTenantID, []latestverdicts.ProjectCommit{commitOf(t, project, "sha-1")}, false)

	require.NoError(t, err)
	found := verdicts[commitOf(t, project, "sha-1")]
	assert.True(t, analysisEpoch.Add(time.Hour).Equal(found.StartedAt), "the latest run started later")
	assert.True(t, analysisEpoch.Equal(found.CommitSeenAt), "the commit was first seen with the first run")
}
