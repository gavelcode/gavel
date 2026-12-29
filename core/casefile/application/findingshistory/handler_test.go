package findingshistory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/findingshistory"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const (
	testTenant = "22222222-2222-2222-2222-222222222222"
	projectOne = "33333333-3333-3333-3333-333333333331"
	projectTwo = "33333333-3333-3333-3333-333333333332"
)

var now = time.Date(2026, 3, 10, 15, 30, 0, 0, time.UTC)

type fakeFinder struct {
	totals   map[string]int
	err      error
	calls    int
	tenant   tenant.TenantID
	followed []listfindings.ProjectBranch
	days     []time.Time
}

func (f *fakeFinder) TotalsByDay(_ context.Context, tenantID tenant.TenantID, followed []listfindings.ProjectBranch, days []time.Time) ([]findingshistory.Day, error) {
	f.calls++
	f.tenant = tenantID
	f.followed = followed
	f.days = days
	if f.err != nil {
		return nil, f.err
	}
	answered := make([]findingshistory.Day, 0, len(days))
	for _, day := range days {
		answered = append(answered, findingshistory.Day{Date: day, TotalFindings: counted(f.totals[day.Format(time.DateOnly)])})
	}
	return answered, nil
}

type fakeGavelspaces struct {
	ids   map[string][]projectvo.ProjectID
	err   error
	asked []string
}

func (f *fakeGavelspaces) ProjectIDsOf(_ context.Context, _ tenant.TenantID, gavelspace string) ([]projectvo.ProjectID, error) {
	f.asked = append(f.asked, gavelspace)
	return f.ids[gavelspace], f.err
}

type fakeFollowed struct {
	followed []listfindings.ProjectBranch
	err      error
	asked    []projectvo.ProjectID
}

func (f *fakeFollowed) FollowedBranchesOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) ([]listfindings.ProjectBranch, error) {
	f.asked = projectIDs
	return f.followed, f.err
}

func projectIDOf(t *testing.T, raw string) projectvo.ProjectID {
	t.Helper()
	id, err := projectvo.ParseProjectID(raw)
	require.NoError(t, err)
	return id
}

func branchOf(t *testing.T, raw string) casefilevo.Branch {
	t.Helper()
	branch, err := casefilevo.NewBranch(raw)
	require.NoError(t, err)
	return branch
}

type fixture struct {
	finder      *fakeFinder
	gavelspaces *fakeGavelspaces
	followed    *fakeFollowed
	handler     *findingshistory.Handler
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	finder := &fakeFinder{totals: map[string]int{}}
	gavelspaces := &fakeGavelspaces{ids: map[string][]projectvo.ProjectID{"core": {projectIDOf(t, projectOne), projectIDOf(t, projectTwo)}}}
	followed := &fakeFollowed{followed: []listfindings.ProjectBranch{
		{ProjectID: projectIDOf(t, projectOne), Branch: branchOf(t, "main")},
		{ProjectID: projectIDOf(t, projectTwo), Branch: branchOf(t, "develop")},
	}}
	handler := findingshistory.NewHandler(finder, gavelspaces, followed, func() time.Time { return now })
	return fixture{finder: finder, gavelspaces: gavelspaces, followed: followed, handler: handler}
}

func queryOf(t *testing.T, gavelspace string, days int) findingshistory.Query {
	t.Helper()
	query, err := findingshistory.NewQuery(testTenant, gavelspace, days)
	require.NoError(t, err)
	return query
}

func TestNewQueryRefusesWhatIsNotAWindowOfAGavelspace(t *testing.T) {
	tests := []struct {
		name       string
		tenant     string
		gavelspace string
		days       int
	}{
		{name: "emptyTenant", tenant: "", gavelspace: "core", days: 7},
		{name: "tenantNotAUuid", tenant: "nope", gavelspace: "core", days: 7},
		{name: "blankGavelspace", tenant: testTenant, gavelspace: "  ", days: 7},
		{name: "zeroDays", tenant: testTenant, gavelspace: "core", days: 0},
		{name: "negativeDays", tenant: testTenant, gavelspace: "core", days: -3},
		{name: "moreThanNinetyDays", tenant: testTenant, gavelspace: "core", days: 91},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := findingshistory.NewQuery(testCase.tenant, testCase.gavelspace, testCase.days)

			require.ErrorIs(t, err, findingshistory.ErrInvalidQuery)
			assert.Equal(t, failure.Validation, failure.Of(err))
		})
	}
}

func TestNewQueryAcceptsTheLimitsOfTheWindow(t *testing.T) {
	for _, days := range []int{1, 90} {
		query, err := findingshistory.NewQuery(testTenant, "core", days)

		require.NoError(t, err)
		assert.Equal(t, days, query.Days())
		assert.Equal(t, "core", query.Gavelspace())
		assert.Equal(t, testTenant, query.TenantID().String())
	}
}

func TestNewHandlerPanicsWhenACollaboratorIsMissing(t *testing.T) {
	finder, gavelspaces, followed := &fakeFinder{}, &fakeGavelspaces{}, &fakeFollowed{}
	clock := func() time.Time { return now }

	assert.Panics(t, func() { findingshistory.NewHandler(nil, gavelspaces, followed, clock) })
	assert.Panics(t, func() { findingshistory.NewHandler(finder, nil, followed, clock) })
	assert.Panics(t, func() { findingshistory.NewHandler(finder, gavelspaces, nil, clock) })
	assert.Panics(t, func() { findingshistory.NewHandler(finder, gavelspaces, followed, nil) })
}

func TestExecuteAsksForEveryUTCDayOfTheWindowEndingTodayOldestFirst(t *testing.T) {
	world := newFixture(t)
	world.finder.totals = map[string]int{"2026-03-08": 5, "2026-03-10": 9}

	result, err := world.handler.Execute(context.Background(), queryOf(t, "core", 3))

	require.NoError(t, err)
	require.Len(t, result.Items, 3)
	assert.Equal(t, []string{"2026-03-08", "2026-03-09", "2026-03-10"}, []string{
		result.Items[0].Date.Format(time.DateOnly), result.Items[1].Date.Format(time.DateOnly), result.Items[2].Date.Format(time.DateOnly),
	})
	assert.Equal(t, []int{5, 0, 9}, []int{*result.Items[0].TotalFindings, *result.Items[1].TotalFindings, *result.Items[2].TotalFindings})
	assert.Equal(t, 1, world.finder.calls)
	assert.Equal(t, time.UTC, world.finder.days[0].Location())
	assert.Equal(t, 0, world.finder.days[0].Hour())
}

func TestExecuteTakesTheDayFromTheClockInUTCEvenWhenTheClockIsElsewhere(t *testing.T) {
	world := newFixture(t)
	elsewhere := time.FixedZone("west", -8*3600)
	handler := findingshistory.NewHandler(world.finder, world.gavelspaces, world.followed, func() time.Time {
		return time.Date(2026, 3, 9, 20, 0, 0, 0, elsewhere)
	})

	result, err := handler.Execute(context.Background(), queryOf(t, "core", 1))

	require.NoError(t, err)
	require.Len(t, result.Items, 1)
	assert.Equal(t, "2026-03-10", result.Items[0].Date.Format(time.DateOnly))
}

func TestExecuteScopesTheFinderToTheBranchEachProjectFollows(t *testing.T) {
	world := newFixture(t)

	_, err := world.handler.Execute(context.Background(), queryOf(t, "core", 7))

	require.NoError(t, err)
	assert.Equal(t, []string{"core"}, world.gavelspaces.asked)
	assert.Equal(t, []string{projectOne, projectTwo}, []string{world.followed.asked[0].String(), world.followed.asked[1].String()})
	assert.Equal(t, testTenant, world.finder.tenant.String())
	require.Len(t, world.finder.followed, 2)
	assert.Equal(t, "develop", world.finder.followed[1].Branch.String())
}

func TestExecuteAnswersEveryDayWithZeroForAGavelspaceWithoutProjects(t *testing.T) {
	world := newFixture(t)

	result, err := world.handler.Execute(context.Background(), queryOf(t, "unknown", 7))

	require.NoError(t, err)
	require.Len(t, result.Items, 7)
	for _, item := range result.Items {
		require.NotNil(t, item.TotalFindings)
		assert.Zero(t, *item.TotalFindings)
	}
	assert.Zero(t, world.finder.calls)
	assert.Equal(t, "2026-03-04", result.Items[0].Date.Format(time.DateOnly))
	assert.Equal(t, "2026-03-10", result.Items[6].Date.Format(time.DateOnly))
}

func TestExecuteSaysNothingIsKnownWhenTheProjectsFollowNoBranch(t *testing.T) {
	world := newFixture(t)
	world.followed.followed = nil

	result, err := world.handler.Execute(context.Background(), queryOf(t, "core", 2))

	require.NoError(t, err)
	require.Len(t, result.Items, 2)
	for _, item := range result.Items {
		assert.Nil(t, item.TotalFindings)
	}
	assert.Zero(t, world.finder.calls)
}

func TestExecuteSaysWhatItWasDoingWhenACollaboratorFails(t *testing.T) {
	boom := errors.New("boom")

	world := newFixture(t)
	world.gavelspaces.err = boom
	_, err := world.handler.Execute(context.Background(), queryOf(t, "core", 7))
	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "projects of gavelspace core")

	world = newFixture(t)
	world.followed.err = boom
	_, err = world.handler.Execute(context.Background(), queryOf(t, "core", 7))
	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "branches followed")

	world = newFixture(t)
	world.finder.err = boom
	_, err = world.handler.Execute(context.Background(), queryOf(t, "core", 7))
	require.ErrorIs(t, err, boom)
	assert.Contains(t, err.Error(), "findings history of gavelspace core")
}

func counted(count int) *int { return &count }
