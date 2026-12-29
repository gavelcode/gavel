package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	"github.com/usegavel/gavel/core/casefile/casefiletest"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/casefile/domain/valueobjects/evidence/finding"
	casefilepostgres "github.com/usegavel/gavel/core/casefile/infrastructure/postgres"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

func historyDays(first string, count int) []time.Time {
	start, err := time.Parse(time.DateOnly, first)
	if err != nil {
		panic(err)
	}
	days := make([]time.Time, 0, count)
	for offset := 0; offset < count; offset++ {
		days = append(days, start.AddDate(0, 0, offset))
	}
	return days
}

func followedOn(t *testing.T, branch string, ids ...projectvo.ProjectID) []listfindings.ProjectBranch {
	t.Helper()
	followed := make([]listfindings.ProjectBranch, 0, len(ids))
	for _, id := range ids {
		followed = append(followed, listfindings.ProjectBranch{ProjectID: id, Branch: casefiletest.Branch(t, branch)})
	}
	return followed
}

func totalsOf(items []findingshistory.Day) []int {
	totals := make([]int, 0, len(items))
	for _, item := range items {
		if item.TotalFindings == nil {
			totals = append(totals, -1)
			continue
		}
		totals = append(totals, *item.TotalFindings)
	}
	return totals
}

func severities(count int) []finding.Severity {
	list := make([]finding.Severity, count)
	for index := range list {
		list[index] = finding.SeverityNote
	}
	return list
}

func TestFindingsHistoryFinderTakesTheLastJudgedRunOfTheDayAndNotTheSum(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	at := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)
	saveAnalysis(t, testDB, project, "morning", at, true, severities(100)...)
	saveAnalysis(t, testDB, project, "noon", at.Add(4*time.Hour), true, severities(100)...)
	saveAnalysis(t, testDB, project, "evening", at.Add(10*time.Hour), true, severities(7)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 3))

	require.NoError(t, err)
	assert.Equal(t, []int{-1, 7, 7}, totalsOf(items))
	assert.Equal(t, []string{"2026-03-01", "2026-03-02", "2026-03-03"}, []string{
		items[0].Date.Format(time.DateOnly), items[1].Date.Format(time.DateOnly), items[2].Date.Format(time.DateOnly),
	})
}

func TestFindingsHistoryFinderIgnoresARunOnAnotherBranch(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	at := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	saveAnalysis(t, testDB, project, "main-run", at, true, severities(3)...)
	saveAnalysisOn(t, testDB, project, "feature", "feature-run", at.Add(time.Hour), true, severities(50)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 1))

	require.NoError(t, err)
	assert.Equal(t, []int{3}, totalsOf(items))
}

func TestFindingsHistoryFinderFollowsTheBranchOfEachProject(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	onMain := insertProjectNamed(t, testDB, testTenantID, "on-main")
	onDevelop := insertProjectNamed(t, testDB, testTenantID, "on-develop")
	at := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	saveAnalysis(t, testDB, onMain, "m1", at, true, severities(2)...)
	saveAnalysisOn(t, testDB, onMain, "develop", "m2", at.Add(time.Hour), true, severities(40)...)
	saveAnalysis(t, testDB, onDevelop, "d1", at, true, severities(60)...)
	saveAnalysisOn(t, testDB, onDevelop, "develop", "d2", at.Add(time.Hour), true, severities(5)...)
	followed := append(followedOn(t, "main", onMain.ID()), followedOn(t, "develop", onDevelop.ID())...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followed, historyDays("2026-03-01", 1))

	require.NoError(t, err)
	assert.Equal(t, []int{7}, totalsOf(items))
}

func TestFindingsHistoryFinderIgnoresARunThatIsNotJudged(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	at := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	saveAnalysis(t, testDB, project, "judged", at, true, severities(4)...)
	saveAnalysis(t, testDB, project, "open", at.Add(2*time.Hour), false, severities(90)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 2))

	require.NoError(t, err)
	assert.Equal(t, []int{4, 4}, totalsOf(items))
}

func TestFindingsHistoryFinderCountsARunOlderThanTheWindow(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "quiet")
	saveAnalysis(t, testDB, project, "old", time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC), true, severities(6)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 3))

	require.NoError(t, err)
	assert.Equal(t, []int{6, 6, 6}, totalsOf(items))
}

func TestFindingsHistoryFinderKeepsTheValueOfADayWithoutRuns(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveAnalysis(t, testDB, project, "first", time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC), true, severities(5)...)
	saveAnalysis(t, testDB, project, "second", time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC), true, severities(2)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 5))

	require.NoError(t, err)
	assert.Equal(t, []int{5, 5, 5, 2, 2}, totalsOf(items))
}

func TestFindingsHistoryFinderAddsTheProjectsAndSkipsTheOnesWithoutARun(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	alpha := insertProjectNamed(t, testDB, testTenantID, "alpha")
	beta := insertProjectNamed(t, testDB, testTenantID, "beta")
	gamma := insertProjectNamed(t, testDB, testTenantID, "gamma")
	saveAnalysis(t, testDB, alpha, "a", time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC), true, severities(3)...)
	saveAnalysis(t, testDB, beta, "b", time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC), true, severities(4)...)
	saveAnalysis(t, testDB, gamma, "g", time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC), false, severities(99)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", alpha.ID(), beta.ID(), gamma.ID()), historyDays("2026-03-01", 3))

	require.NoError(t, err)
	assert.Equal(t, []int{3, 7, 7}, totalsOf(items))
}

func TestFindingsHistoryFinderPutsARunAtMidnightInTheDayThatStartsThere(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveAnalysis(t, testDB, project, "before", time.Date(2026, 3, 1, 23, 59, 59, 0, time.UTC), true, severities(1)...)
	saveAnalysis(t, testDB, project, "midnight", time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC), true, severities(8)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 2))

	require.NoError(t, err)
	assert.Equal(t, []int{1, 8}, totalsOf(items))
}

func TestFindingsHistoryFinderSaysUnknownForEveryDayOfAProjectNeverAnalysed(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "empty")

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 3))

	require.NoError(t, err)
	assert.Equal(t, []int{-1, -1, -1}, totalsOf(items))
}

func TestFindingsHistoryFinderNeverCountsTheRunsOfAnotherTenant(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	mine := insertProjectNamed(t, testDB, testTenantID, "mine")
	theirs := seedOtherTenantWithProject(t, testDB)
	at := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	saveAnalysis(t, testDB, mine, "mine-1", at, true, severities(2)...)
	saveAnalysis(t, testDB, theirs, "theirs-1", at, true, severities(30)...)
	_, err := testDB.ExecContext(context.Background(), "UPDATE casefiles SET tenant_id = ? WHERE project_id = ?", otherTenantID.UUID(), theirs.ID().String())
	require.NoError(t, err)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", mine.ID(), theirs.ID()), historyDays("2026-03-01", 1))

	require.NoError(t, err)
	assert.Equal(t, []int{2}, totalsOf(items))
}

func TestFindingsHistoryFinderKeepsTheLastMeasuredFigureAcrossARunWhereNobodyLooked(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	at := time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC)
	saveAnalysis(t, testDB, project, "measured", at, true, severities(5)...)
	saveRunNobodyLookedAt(t, testDB, project, "unmeasured", at.Add(24*time.Hour))

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-02", 2))

	require.NoError(t, err)
	assert.Equal(t, []int{5, 5}, totalsOf(items))
}

func TestFindingsHistoryFinderSaysUnknownForADayWhoseOnlyRunsDidNotLookForFindings(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	saveRunNobodyLookedAt(t, testDB, project, "unmeasured", time.Date(2026, 3, 2, 8, 0, 0, 0, time.UTC))

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedOn(t, "main", project.ID()), historyDays("2026-03-01", 3))

	require.NoError(t, err)
	assert.Equal(t, []int{-1, -1, -1}, totalsOf(items))
}

func followedAfterRename(t *testing.T, branch, former string, id projectvo.ProjectID) []listfindings.ProjectBranch {
	t.Helper()
	followed := followedOn(t, branch, id)
	followed[0].Former = []casefilevo.Branch{casefiletest.Branch(t, former)}
	return followed
}

func TestFindingsHistoryFinderKeepsThePastOfAFormerDefaultBranchUntilTheNewOneHasARun(t *testing.T) {
	testDB := setupDB(t)
	finder := casefilepostgres.NewFindingsHistoryFinder(testDB)
	project := insertProjectNamed(t, testDB, testTenantID, "alpha")
	at := time.Date(2026, 3, 1, 8, 0, 0, 0, time.UTC)
	saveAnalysisOn(t, testDB, project, "master", "old", at, true, severities(9)...)
	saveAnalysisOn(t, testDB, project, "main", "new", at.Add(48*time.Hour), true, severities(2)...)
	saveAnalysisOn(t, testDB, project, "master", "stale", at.Add(72*time.Hour), true, severities(30)...)

	items, err := finder.TotalsByDay(context.Background(), testTenantID, followedAfterRename(t, "main", "master", project.ID()), historyDays("2026-03-01", 5))

	require.NoError(t, err)
	assert.Equal(t, []int{9, 9, 2, 2, 2}, totalsOf(items))
	assert.Equal(t, [][]string{{"master"}, {"master"}, nil, nil, nil}, formerBranchesOf(items), "the answer says which branch stands in")
}

func formerBranchesOf(items []findingshistory.Day) [][]string {
	former := make([][]string, 0, len(items))
	for _, item := range items {
		former = append(former, item.FormerBranches)
	}
	return former
}
