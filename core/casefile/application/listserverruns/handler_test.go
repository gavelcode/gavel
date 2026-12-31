package listserverruns_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/listserverruns"
	"github.com/usegavel/gavel/core/casefile/application/runscope"
)

func TestNewQuery_RejectsAnEmptyProject(t *testing.T) {
	_, err := listserverruns.NewQuery("  ", 10)

	require.ErrorIs(t, err, listserverruns.ErrInvalidQuery)
}

func TestNewQuery_KeepsTheProjectAndTheLimit(t *testing.T) {
	query, err := listserverruns.NewQuery("core", 5)

	require.NoError(t, err)
	assert.Equal(t, "core", query.Project())
	assert.Equal(t, 5, query.Limit())
}

func TestHandler_ListsTheRunsInTheOrderTheFinderGivesThem(t *testing.T) {
	coverage := 91.5
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "newer", Branch: "main", CoveragePercent: &coverage, TotalFindings: found(3), NewFindings: 1, ResolvedFindings: 2, VerdictOutcome: "pass", CreatedAt: time.Unix(20, 0)},
		{CommitSHA: "older", Branch: "feat", VerdictOutcome: "fail", CreatedAt: time.Unix(10, 0)},
	}}
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, finder.runs, result.Runs)
	assert.Equal(t, "core", finder.project)
	assert.Equal(t, 7, finder.limit)
}

func TestHandler_WorksOutTheTrendOnceFromTheRunsNewestFirst(t *testing.T) {
	newest, oldest := 95.0, 90.0
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "c", CoveragePercent: &newest, TotalFindings: found(10), VerdictOutcome: "pass", JudgedByGate: true},
		{CommitSHA: "b", TotalFindings: found(12), VerdictOutcome: "fail", JudgedByGate: true},
		{CommitSHA: "a", CoveragePercent: &oldest, TotalFindings: found(15), VerdictOutcome: "pass", JudgedByGate: true},
	}}
	query, err := listserverruns.NewQuery("core", 3)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	trend := result.Trend
	assert.Equal(t, 3, trend.Runs)
	assert.Equal(t, 2, trend.Passed)
	require.NotNil(t, trend.CoverageChange)
	assert.InDelta(t, 5.0, *trend.CoverageChange, 0.0001)
	assert.Equal(t, listserverruns.Improving, trend.CoverageDirection)
	require.NotNil(t, trend.LatestFindings)
	assert.Equal(t, 10, *trend.LatestFindings)
	require.NotNil(t, trend.FindingsChange)
	assert.Equal(t, -5, *trend.FindingsChange)
	assert.Equal(t, listserverruns.Improving, trend.FindingsDirection, "fewer findings is an improvement")
}

func TestHandler_ACoverageThatWasNotMeasuredAtBothEndsHasNoChange(t *testing.T) {
	only := 90.0
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "b", CoveragePercent: &only, TotalFindings: found(3)},
		{CommitSHA: "a", TotalFindings: found(1)},
	}}
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Nil(t, result.Trend.CoverageChange)
	assert.Equal(t, listserverruns.Worsening, result.Trend.FindingsDirection)
}

func TestHandler_TheChangeOfCoverageIsTheOneTheJudgeWouldSay(t *testing.T) {
	newest, oldest := 80.0, 79.9
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "b", CoveragePercent: &newest}, {CommitSHA: "a", CoveragePercent: &oldest},
	}}
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	require.NotNil(t, result.Trend.CoverageChange)
	assert.Equal(t, 0.1, *result.Trend.CoverageChange)
}

func TestHandler_ACoverageMeasuredOverAnotherScopeIsNotComparedWithThisOne(t *testing.T) {
	newest, oldest := 90.0, 60.0
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "b", CoveragePercent: &newest, Scope: &runscope.Scope{Pattern: "//core/..."}},
		{CommitSHA: "a", CoveragePercent: &oldest, Scope: &runscope.Scope{Pattern: "//apps/..."}},
	}}
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Nil(t, result.Trend.CoverageChange)
	require.NotNil(t, result.Trend.LatestCoverage)
	assert.Equal(t, 90.0, *result.Trend.LatestCoverage)
}

func TestHandler_ACoverageTheServerAnswersAndCannotBeReadIsAnErrorNotAnUnmeasuredRun(t *testing.T) {
	unreadable, fine := 140.0, 60.0
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "b", CoveragePercent: &unreadable},
		{CommitSHA: "a", CoveragePercent: &fine},
	}}
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.ErrorContains(t, err, "run b")
	require.ErrorContains(t, err, "coverage")
}

func TestHandler_AScopeTheServerAnswersAndCannotBeReadIsAnErrorNotAnUnknownScope(t *testing.T) {
	newest, oldest := 90.0, 60.0
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "b", CoveragePercent: &newest, Scope: &runscope.Scope{Pattern: "core"}},
		{CommitSHA: "a", CoveragePercent: &oldest, Scope: &runscope.Scope{Pattern: "//core/..."}},
	}}
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.ErrorContains(t, err, "run b")
	require.ErrorContains(t, err, "scope")
}

func TestHandler_ACoverageMeasuredOverTheSameScopeIsCompared(t *testing.T) {
	newest, oldest := 90.0, 60.0
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "b", CoveragePercent: &newest, Scope: &runscope.Scope{Pattern: "//core/...", Excludes: []string{"//core/gen/..."}}},
		{CommitSHA: "a", CoveragePercent: &oldest, Scope: &runscope.Scope{Pattern: "//core/...", Excludes: []string{"//core/gen/..."}}},
	}}
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	require.NotNil(t, result.Trend.CoverageChange)
	assert.Equal(t, 30.0, *result.Trend.CoverageChange)
}

func TestHandler_ALossTooSmallToShowIsNotAnImprovementOrAWorsening(t *testing.T) {
	newest, oldest := 80.0, 80.004
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "b", CoveragePercent: &newest}, {CommitSHA: "a", CoveragePercent: &oldest},
	}}
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, listserverruns.Worsening, result.Trend.CoverageDirection, "-0.004 reads as -0.1%")
}

func TestHandler_WithoutRunsThereIsNoTrend(t *testing.T) {
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(&fakeFinder{defaultBranch: "main"}, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Zero(t, result.Trend.Runs)
}

func TestHandler_ReturnsTheFinderError(t *testing.T) {
	failure := errors.New("unreachable")
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(&fakeFinder{defaultBranch: "main", err: failure}, &fakeKeys{}).Execute(context.Background(), query)

	require.ErrorIs(t, err, failure)
}

func TestNewHandler_RejectsAMissingFinder(t *testing.T) {
	assert.Panics(t, func() { listserverruns.NewHandler(nil, &fakeKeys{}) })
}

func TestNewHandler_RejectsMissingKeys(t *testing.T) {
	assert.Panics(t, func() { listserverruns.NewHandler(&fakeFinder{}, nil) })
}

func TestHandler_AsksTheServerForTheKeyOfTheProjectThatGavelYamlDeclaresWithThatName(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "main"}
	keys := &fakeKeys{keys: map[string]string{"My Project": "my-project"}}
	query, err := listserverruns.NewQuery("My Project", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(finder, keys).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "my-project", finder.project)
}

func TestHandler_AsksTheServerForTheTextAsGivenWhenGavelYamlDeclaresNoProjectWithThatName(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "main"}
	query, err := listserverruns.NewQuery("created-in-the-web", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(finder, &fakeKeys{keys: map[string]string{"other": "other"}}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "created-in-the-web", finder.project)
}

func TestHandler_AnUnreadableGavelYamlIsNotAnError(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "main"}
	logs := &bytes.Buffer{}
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)
	handler := listserverruns.NewHandler(finder, &fakeKeys{err: errors.New("no gavel.yaml")},
		listserverruns.WithLogger(slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))))

	_, err = handler.Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "core", finder.project)
	assert.Contains(t, logs.String(), "level=DEBUG")
	assert.NotContains(t, logs.String(), "level=WARN")
}

func TestNewQuery_RejectsABranchTogetherWithAllBranches(t *testing.T) {
	_, err := listserverruns.NewQuery("core", 5, listserverruns.WithBranch("main"), listserverruns.WithAllBranches())

	require.ErrorIs(t, err, listserverruns.ErrInvalidQuery)
}

func TestNewQuery_KeepsTheBranchAndTheChoiceOfEveryBranch(t *testing.T) {
	onBranch, err := listserverruns.NewQuery("core", 5, listserverruns.WithBranch("release"))
	require.NoError(t, err)
	onAll, err := listserverruns.NewQuery("core", 5, listserverruns.WithAllBranches())
	require.NoError(t, err)

	assert.Equal(t, "release", onBranch.Branch())
	assert.False(t, onBranch.AllBranches())
	assert.Empty(t, onAll.Branch())
	assert.True(t, onAll.AllBranches())
}

func TestHandler_ListsTheRunsOfTheDefaultBranchOfTheServerWhenNoBranchIsAsked(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "trunk"}
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "trunk", finder.branch)
	assert.Equal(t, 7, finder.limit)
	assert.Equal(t, "trunk", result.Branch)
	assert.False(t, result.AllBranches)
}

func TestHandler_AsksForTheDefaultBranchOfTheProjectByItsKey(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "trunk"}
	keys := &fakeKeys{keys: map[string]string{"My Project": "my-project"}}
	query, err := listserverruns.NewQuery("My Project", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(finder, keys).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, []string{"my-project"}, finder.defaultAsked)
}

func TestHandler_ListsTheRunsOfTheBranchAskedWithoutAskingForTheDefaultOne(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "trunk"}
	query, err := listserverruns.NewQuery("core", 7, listserverruns.WithBranch("release"))
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, "release", finder.branch)
	assert.Equal(t, "release", result.Branch)
	assert.Empty(t, finder.defaultAsked)
}

func TestHandler_ListsTheRunsOfEveryBranchWithoutAskingForTheDefaultOne(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "trunk"}
	query, err := listserverruns.NewQuery("core", 7, listserverruns.WithAllBranches())
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Empty(t, finder.branch)
	assert.Empty(t, result.Branch)
	assert.True(t, result.AllBranches)
	assert.Empty(t, finder.defaultAsked)
}

func TestHandler_FailsWhenTheDefaultBranchCannotBeKnown(t *testing.T) {
	cause := errors.New("status 503")
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(&fakeFinder{defaultErr: cause}, &fakeKeys{}).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "default branch")
	assert.Contains(t, err.Error(), "core")
}

func TestHandler_FailsWhenTheServerHasNoDefaultBranchForTheProject(t *testing.T) {
	query, err := listserverruns.NewQuery("core", 7)
	require.NoError(t, err)

	_, err = listserverruns.NewHandler(&fakeFinder{}, &fakeKeys{}).Execute(context.Background(), query)

	var missing listserverruns.NoDefaultBranchError
	require.ErrorAs(t, err, &missing)
	assert.Equal(t, "core", missing.Project)
}

func TestNewQuery_RefusesALimitThatAsksForNothing(t *testing.T) {
	for _, limit := range []int{0, -1} {
		_, err := listserverruns.NewQuery("core", limit)

		require.ErrorIs(t, err, listserverruns.ErrInvalidQuery)
		assert.Contains(t, err.Error(), "limit must be at least 1")
	}
}

func TestHandler_ARefusalCarriesTheReasonOfTheServerAndSaysWhetherItIsAMissingPermission(t *testing.T) {
	cases := map[string]struct {
		reason     string
		permission bool
	}{
		"the token lacks the scope": {reason: "this token may not read the casefiles of a project: it has only the project_sync scope", permission: true},
		"the user lacks the right":  {reason: "you may not read the casefiles of a project", permission: true},
		"the password is to change": {reason: "the password must be changed before anything else", permission: false},
	}
	for name, each := range cases {
		t.Run(name, func(t *testing.T) {
			finder := &fakeFinder{runs: nil, err: fmt.Errorf("list: %w", refusedWithError{reason: each.reason, missing: each.permission})}
			query, err := listserverruns.NewQuery("core", 5, listserverruns.WithBranch("main"))
			require.NoError(t, err)

			_, err = listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

			var refused listserverruns.RefusedError
			require.ErrorAs(t, err, &refused)
			assert.Equal(t, each.reason, refused.Reason())
			assert.Equal(t, each.permission, refused.LacksPermission())
			require.ErrorIs(t, err, listserverruns.ErrForbidden)
		})
	}
}

type refusedWithError struct {
	reason  string
	missing bool
}

func (e refusedWithError) Error() string           { return "status 403: " + e.reason }
func (e refusedWithError) Is(target error) bool    { return target == listserverruns.ErrForbidden }
func (e refusedWithError) Status() int             { return 403 }
func (e refusedWithError) Reason() string          { return e.reason }
func (e refusedWithError) MissingPermission() bool { return e.missing }

func TestNewQuery_ABranchGivenEmptyIsRefusedAndNamed(t *testing.T) {
	_, err := listserverruns.NewQuery("core", 10, listserverruns.WithBranch(" "))

	var empty listserverruns.EmptyOptionError
	require.ErrorAs(t, err, &empty)
	assert.Equal(t, "branch", empty.Option)
	assert.ErrorIs(t, err, listserverruns.ErrInvalidQuery)
}

func found(count int) *int { return &count }

func TestHandler_TheTrendOfFindingsComparesTheRunsWhereSomebodyLooked(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "d", VerdictOutcome: "pass"},
		{CommitSHA: "c", TotalFindings: found(6), VerdictOutcome: "pass"},
		{CommitSHA: "b", VerdictOutcome: "pass"},
		{CommitSHA: "a", TotalFindings: found(9), VerdictOutcome: "pass"},
	}}
	query, err := listserverruns.NewQuery("core", 4)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	require.NotNil(t, result.Trend.LatestFindings)
	assert.Equal(t, 6, *result.Trend.LatestFindings)
	require.NotNil(t, result.Trend.FindingsChange)
	assert.Equal(t, -3, *result.Trend.FindingsChange)
	assert.Equal(t, listserverruns.Improving, result.Trend.FindingsDirection)
}

func TestHandler_WhenNobodyLookedInAnyRunTheTrendOfFindingsIsUnknownAndNotImproving(t *testing.T) {
	finder := &fakeFinder{defaultBranch: "main", runs: []listserverruns.RunView{
		{CommitSHA: "b", VerdictOutcome: "pass"},
		{CommitSHA: "a", VerdictOutcome: "pass"},
	}}
	query, err := listserverruns.NewQuery("core", 2)
	require.NoError(t, err)

	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Nil(t, result.Trend.LatestFindings)
	assert.Nil(t, result.Trend.FindingsChange)
	assert.Equal(t, listserverruns.Steady, result.Trend.FindingsDirection)
}

func resultOf(t *testing.T, runs ...listserverruns.RunView) listserverruns.Result {
	t.Helper()
	finder := &fakeFinder{defaultBranch: "main", runs: runs}
	query, err := listserverruns.NewQuery("core", 20)
	require.NoError(t, err)
	result, err := listserverruns.NewHandler(finder, &fakeKeys{}).Execute(context.Background(), query)
	require.NoError(t, err)
	return result
}

func TestHandler_CountsAsPassedOnlyTheRunsAGateJudged(t *testing.T) {
	result := resultOf(t,
		listserverruns.RunView{CommitSHA: "c", VerdictOutcome: "pass", JudgedByGate: true},
		listserverruns.RunView{CommitSHA: "b", VerdictOutcome: "fail", JudgedByGate: true},
		listserverruns.RunView{CommitSHA: "a", VerdictOutcome: "pass"},
	)

	assert.Equal(t, 3, result.Trend.Runs)
	assert.Equal(t, 1, result.Trend.Passed)
	assert.Equal(t, 1, result.Trend.WithoutGate)
}

func TestHandler_CountsAsWithoutGateTheRunThatFailedWithoutOne(t *testing.T) {
	result := resultOf(t,
		listserverruns.RunView{CommitSHA: "b", VerdictOutcome: "fail"},
		listserverruns.RunView{CommitSHA: "a", VerdictOutcome: "pass"},
	)

	assert.Equal(t, 0, result.Trend.Passed)
	assert.Equal(t, 2, result.Trend.WithoutGate)
}

func TestHandler_CountsNoRunWithoutGateWhenAGateJudgedThemAll(t *testing.T) {
	result := resultOf(t,
		listserverruns.RunView{CommitSHA: "b", VerdictOutcome: "fail", JudgedByGate: true},
		listserverruns.RunView{CommitSHA: "a", VerdictOutcome: "pass", JudgedByGate: true},
	)

	assert.Equal(t, 1, result.Trend.Passed)
	assert.Equal(t, 0, result.Trend.WithoutGate)
	assert.Empty(t, result.Notes)
}

func TestHandler_NamesTheRunsThatNoGateJudgedAndNotTheProject(t *testing.T) {
	result := resultOf(t,
		listserverruns.RunView{CommitSHA: "ccccccc111", VerdictOutcome: "pass", JudgedByGate: true},
		listserverruns.RunView{CommitSHA: "bbbbbbb222", VerdictOutcome: "fail"},
		listserverruns.RunView{CommitSHA: "aaaaaaa333", VerdictOutcome: "pass"},
	)

	assert.Equal(t, []string{"No quality gate judged the runs of bbbbbbb, aaaaaaa: nothing was demanded of them."}, result.Notes)
}

func TestHandler_NamesTheOneRunThatNoGateJudged(t *testing.T) {
	result := resultOf(t,
		listserverruns.RunView{CommitSHA: "ccccccc111", VerdictOutcome: "pass", JudgedByGate: true},
		listserverruns.RunView{CommitSHA: "aaaaaaa333", VerdictOutcome: "pass"},
	)

	assert.Equal(t, []string{"No quality gate judged the run of aaaaaaa: nothing was demanded of it."}, result.Notes)
}

func TestHandler_NamesAtMostThreeRunsThatNoGateJudged(t *testing.T) {
	result := resultOf(t,
		listserverruns.RunView{CommitSHA: "1111111x", VerdictOutcome: "pass"},
		listserverruns.RunView{CommitSHA: "2222222x", VerdictOutcome: "pass"},
		listserverruns.RunView{CommitSHA: "3333333x", VerdictOutcome: "pass"},
		listserverruns.RunView{CommitSHA: "4444444x", VerdictOutcome: "pass"},
		listserverruns.RunView{CommitSHA: "5555555x", VerdictOutcome: "pass"},
	)

	assert.Equal(t, []string{"No quality gate judged the runs of 1111111, 2222222, 3333333 and 2 more: nothing was demanded of them."}, result.Notes)
}

func TestHandler_SaysNothingOfTheProjectOfToday(t *testing.T) {
	result := resultOf(t, listserverruns.RunView{CommitSHA: "aaaaaaa333", VerdictOutcome: "pass"})

	assert.NotContains(t, result.Notes[0], "core")
	assert.NotContains(t, result.Notes[0], "is set for")
}
