package latestanalyses_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/usegavel/gavel/core/casefile/application/latestanalyses"
	"github.com/usegavel/gavel/core/casefile/application/listfindings"
	casefilevo "github.com/usegavel/gavel/core/casefile/domain/valueobjects"
	"github.com/usegavel/gavel/core/organization/domain/valueobjects/tenant"
	"github.com/usegavel/gavel/core/platform/domain/failure"
	projectvo "github.com/usegavel/gavel/core/project/domain/valueobjects"
)

const testTenant = "22222222-2222-2222-2222-222222222222"

type fakeFinder struct {
	analyses   map[string]latestanalyses.Analysis
	err        error
	calls      int
	tenantID   tenant.TenantID
	projectIDs []projectvo.ProjectID
	branches   []string
	former     [][]string
}

type fakeFollowed struct {
	former map[string][]string
	err    error
	asked  []projectvo.ProjectID
}

func (f *fakeFollowed) FollowedBranchesOf(_ context.Context, _ tenant.TenantID, projectIDs []projectvo.ProjectID) ([]listfindings.ProjectBranch, error) {
	f.asked = projectIDs
	if f.err != nil {
		return nil, f.err
	}
	var answered []listfindings.ProjectBranch
	for _, id := range projectIDs {
		pair := listfindings.ProjectBranch{ProjectID: id}
		for _, name := range f.former[id.String()] {
			branch, err := casefilevo.NewBranch(name)
			if err != nil {
				panic(err)
			}
			pair.Former = append(pair.Former, branch)
		}
		answered = append(answered, pair)
	}
	return answered, nil
}

func (f *fakeFinder) LatestAnalyses(_ context.Context, tenantID tenant.TenantID, followed []latestanalyses.ProjectBranch) (map[string]latestanalyses.Analysis, error) {
	f.calls++
	f.tenantID = tenantID
	f.projectIDs, f.branches, f.former = nil, nil, nil
	for _, pair := range followed {
		f.projectIDs = append(f.projectIDs, pair.ProjectID())
		f.branches = append(f.branches, pair.Branch().String())
		former := make([]string, 0, len(pair.Former()))
		for _, branch := range pair.Former() {
			former = append(former, branch.String())
		}
		f.former = append(f.former, former)
	}
	return f.analyses, f.err
}

func TestNewQueryRejectsAnEmptyTenantAndAnIdThatIsNotAUUID(t *testing.T) {
	_, err := latestanalyses.NewQuery("", []latestanalyses.Request{{ProjectID: uuid.NewString(), Branch: "main"}})
	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)

	_, err = latestanalyses.NewQuery(testTenant, []latestanalyses.Request{{ProjectID: "nope", Branch: "main"}})
	require.ErrorIs(t, err, latestanalyses.ErrInvalidQuery)
	assert.Equal(t, failure.Validation, failure.Of(err))
}

func TestNewHandlerPanicsOnNil(t *testing.T) {
	assert.Panics(t, func() { latestanalyses.NewHandler(nil, &fakeFollowed{}) })
	assert.Panics(t, func() { latestanalyses.NewHandler(&fakeFinder{}, nil) })
}

func TestExecuteAsksTheFinderOnceForEveryProject(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{analyses: map[string]latestanalyses.Analysis{
		first: {Verdict: "pass", TotalFindings: counted(3), SeverityCounts: map[string]int{"error": 1, "note": 2}},
	}}
	query, err := latestanalyses.NewQuery(testTenant, []latestanalyses.Request{{ProjectID: first, Branch: "main"}, {ProjectID: second, Branch: "develop"}})
	require.NoError(t, err)

	result, err := latestanalyses.NewHandler(finder, &fakeFollowed{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, 1, finder.calls)
	assert.Equal(t, testTenant, finder.tenantID.String())
	assert.Equal(t, []string{first, second}, []string{finder.projectIDs[0].String(), finder.projectIDs[1].String()})
	assert.Equal(t, "pass", result.Analyses[first].Verdict)
	require.NotNil(t, result.Analyses[first].TotalFindings)
	assert.Equal(t, 3, *result.Analyses[first].TotalFindings)
	assert.Equal(t, map[string]int{"error": 1, "note": 2}, result.Analyses[first].SeverityCounts)
	assert.Equal(t, []string{"main", "develop"}, finder.branches)
	assert.NotContains(t, result.Analyses, second)
}

func TestExecuteGivesTheFinderTheFormerBranchesTheProjectFollows(t *testing.T) {
	first, second := uuid.NewString(), uuid.NewString()
	finder := &fakeFinder{}
	followed := &fakeFollowed{former: map[string][]string{first: {"master", "trunk"}}}
	query, err := latestanalyses.NewQuery(testTenant, []latestanalyses.Request{{ProjectID: first, Branch: "main"}, {ProjectID: second, Branch: "develop"}})
	require.NoError(t, err)

	_, err = latestanalyses.NewHandler(finder, followed).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Equal(t, [][]string{{"master", "trunk"}, {}}, finder.former)
	assert.Equal(t, []string{"main", "develop"}, finder.branches)
	assert.Len(t, followed.asked, 2)
}

func TestExecuteReportsAFailureToKnowTheFollowedBranches(t *testing.T) {
	cause := errors.New("project unreadable")
	query, err := latestanalyses.NewQuery(testTenant, []latestanalyses.Request{{ProjectID: uuid.NewString(), Branch: "main"}})
	require.NoError(t, err)

	_, err = latestanalyses.NewHandler(&fakeFinder{}, &fakeFollowed{err: cause}).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "followed")
}

func TestExecuteWithoutProjectsDoesNotAskTheFinder(t *testing.T) {
	finder := &fakeFinder{}
	query, err := latestanalyses.NewQuery(testTenant, nil)
	require.NoError(t, err)

	result, err := latestanalyses.NewHandler(finder, &fakeFollowed{}).Execute(context.Background(), query)

	require.NoError(t, err)
	assert.Zero(t, finder.calls)
	assert.Empty(t, result.Analyses)
}

func TestExecuteReportsAFailureOfTheFinder(t *testing.T) {
	cause := errors.New("connection lost")
	query, err := latestanalyses.NewQuery(testTenant, []latestanalyses.Request{{ProjectID: uuid.NewString(), Branch: "main"}})
	require.NoError(t, err)

	_, err = latestanalyses.NewHandler(&fakeFinder{err: cause}, &fakeFollowed{}).Execute(context.Background(), query)

	require.ErrorIs(t, err, cause)
	assert.Contains(t, err.Error(), "latest analyses")
}

func counted(count int) *int { return &count }
