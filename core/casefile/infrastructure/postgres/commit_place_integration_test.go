package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	casefilelist "github.com/usegavel/gavel/core/casefile/application/list"
	findinglist "github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefileagg "github.com/usegavel/gavel/core/casefile/domain/aggregates/casefile"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	dbpkg "github.com/usegavel/gavel/core/platform/infrastructure/database"
	projectagg "github.com/usegavel/gavel/core/project/domain/aggregates/project"
)

var placeEpoch = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func analyse(t *testing.T, testDB *dbpkg.DB, project projectagg.Project, branch, sha string, startedAt time.Time, findings int) casefileagg.CaseFile {
	t.Helper()
	ctx := context.Background()
	repo := casefilepostgres.NewRepository(testDB)
	commit := newCaseFileAt(t, project.ID(), sha, branch, startedAt)
	seen, known, err := repo.CommitSeenAt(ctx, testTenantID, project.ID(), commit.CommitSHA(), commit.Branch())
	require.NoError(t, err)
	opts := []casefileagg.Option{}
	if known {
		opts = append(opts, casefileagg.CommitFirstSeenAt(seen))
	}
	run := newCaseFileAt(t, project.ID(), sha, branch, startedAt, opts...)
	if findings > 0 {
		require.NoError(t, run.AddEvidence(severityEvidence(t, severities(findings)...), time.Now().UTC()))
	}
	judged, err := judgedCaseFile(t, repo, run, newTestVerdict(t))
	require.NoError(t, err)
	require.NoError(t, repo.Save(ctx, judged))
	stored, err := repo.FindByID(ctx, testTenantID, judged.ID())
	require.NoError(t, err)
	require.NoError(t, repo.ReplaceEarlierRuns(ctx, stored))
	return stored
}

func TestACommitAnalysedAgainDoesNotBecomeTheLatestAnalysis(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	analyse(t, testDB, project, "main", "c1", placeEpoch, 5)
	analyse(t, testDB, project, "main", "c2", placeEpoch.Add(time.Hour), 1)

	analyse(t, testDB, project, "main", "c1", placeEpoch.Add(48*time.Hour), 5)

	latest, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))
	require.NoError(t, err)
	assert.Equal(t, 1, *latest[project.ID().String()].TotalFindings, "the project still shows c2")
}

func TestACommitAnalysedAgainThatIsTheLatestStaysTheLatest(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	analyse(t, testDB, project, "main", "c1", placeEpoch, 5)
	analyse(t, testDB, project, "main", "c2", placeEpoch.Add(time.Hour), 1)
	analyse(t, testDB, project, "main", "c1", placeEpoch.Add(48*time.Hour), 5)

	analyse(t, testDB, project, "main", "c2", placeEpoch.Add(72*time.Hour), 2)

	latest, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))
	require.NoError(t, err)
	assert.Equal(t, 2, *latest[project.ID().String()].TotalFindings, "c2 is still the latest and its new run replaced the old one")
}

func TestAFirstRunInAnotherBranchHasItsOwnPlace(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewLatestAnalysisFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	analyse(t, testDB, project, "main", "c1", placeEpoch, 5)
	analyse(t, testDB, project, "main", "c2", placeEpoch.Add(time.Hour), 1)

	analyse(t, testDB, project, "feature", "c1", placeEpoch.Add(48*time.Hour), 9)

	onMain, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "main", project.ID()))
	require.NoError(t, err)
	assert.Equal(t, 1, *onMain[project.ID().String()].TotalFindings)
	onFeature, err := finder.LatestAnalyses(context.Background(), testTenantID, following(t, "feature", project.ID()))
	require.NoError(t, err)
	assert.Equal(t, 9, *onFeature[project.ID().String()].TotalFindings)
}

func TestTheFindingsOfAProjectAreThoseOfTheLatestCommitNotOfTheLatestRun(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	analyse(t, testDB, project, "main", "c1", placeEpoch, 5)
	second := analyse(t, testDB, project, "main", "c2", placeEpoch.Add(time.Hour), 1)
	analyse(t, testDB, project, "main", "c1", placeEpoch.Add(48*time.Hour), 5)

	items, total, err := casefilepostgres.NewFindingFinder(testDB).List(context.Background(), testTenantID, findinglist.Filters{Followed: onMain(t, project.ID())}, 100, 0)

	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, items, 1)
	assert.Equal(t, second.ID().String(), items[0].CaseFileID)
}

func TestTheHistoryKeepsTheDaysOfACommitThatIsAnalysedAgain(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	day := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	analyse(t, testDB, project, "main", "c1", day, 3)
	analyse(t, testDB, project, "main", "c2", day.AddDate(0, 0, 1), 1)

	analyse(t, testDB, project, "main", "c1", day.AddDate(0, 0, 3), 3)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 5))
	require.NoError(t, err)
	assert.Equal(t, []int{3, 1, 1, 1, 1}, totalsOf(items))
}

func TestTheRunsOfABranchAreListedInTheOrderOfItsCommits(t *testing.T) {
	testDB := setupDB(t)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	analyse(t, testDB, project, "main", "c1", placeEpoch, 5)
	second := analyse(t, testDB, project, "main", "c2", placeEpoch.Add(time.Hour), 1)
	again := analyse(t, testDB, project, "main", "c1", placeEpoch.Add(48*time.Hour), 5)
	finder := casefilepostgres.NewCaseFileFinder(testDB)

	ofTheBranch, _, err := finder.List(context.Background(), testTenantID, casefilelist.Filters{ProjectID: project.ID(), Branch: second.Branch()}, 10, 0)
	require.NoError(t, err)
	activity, _, err := finder.List(context.Background(), testTenantID, casefilelist.Filters{ProjectID: project.ID()}, 10, 0)
	require.NoError(t, err)

	assert.Equal(t, []string{second.ID().String(), again.ID().String()}, idsOf(ofTheBranch), "the history of a branch follows its commits")
	assert.Equal(t, []string{again.ID().String(), second.ID().String()}, idsOf(activity), "without a branch the list is activity")
}

func idsOf(items []casefilelist.CaseFileSummary) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	return ids
}
